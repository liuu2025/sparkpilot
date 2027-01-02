package application

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sparkpilot/server/internal/modules/automation/application"
	"sparkpilot/server/internal/modules/emoji/domain"
	"strings"
	"sync"
	"time"
)

var (
	ErrSyncActive       = errors.New("正在同步官方表情，请稍候")
	ErrNoSyncAccount    = errors.New("暂无可用于同步的已登录抖音号，请先在平台登录一个有效抖音号")
	ErrInvalidEmojiName = errors.New("表情名称无效")
)

const maxEmojiImageBytes = 2 * 1024 * 1024

type Repository interface {
	ListPublic() ([]domain.Emoji, error)
	ListAdmin() ([]domain.Emoji, error)
	GetByID(id int64) (domain.Emoji, error)
	CheckUsable(name string) (bool, string, error)
	ExistingImagePaths() (map[string]string, error)
	SaveSync(items []domain.SyncedEmoji, syncedAt time.Time) (int, error)
	Update(id int64, input domain.UpdateEmojiInput, adminID string, at time.Time) (domain.Emoji, error)
	LastSyncedAt() (*time.Time, error)
	ListSyncAccounts() ([]domain.SyncAccountOption, error)
	ResolveSyncAccount(douyinUID string) (ownerID, uid string, err error)
	AuditSync(adminID, ownerID, douyinUID string, syncedCount int, errMsg string) error
}

type CredentialProvider interface {
	StorageState(ownerID, douyinUID string) ([]byte, error)
}

type Service struct {
	mu          sync.Mutex
	repo        Repository
	factory     application.BrowserFactory
	coordinator *application.Coordinator
	credentials CredentialProvider
	imageDir    string
	httpClient  *http.Client
	syncState   domain.SyncState
}

func New(repo Repository, factory application.BrowserFactory, coordinator *application.Coordinator, credentials CredentialProvider, imageDir string) *Service {
	s := &Service{
		repo:        repo,
		factory:     factory,
		coordinator: coordinator,
		credentials: credentials,
		imageDir:    imageDir,
		httpClient:  &http.Client{Timeout: 10 * time.Second},
		syncState:   domain.SyncState{Status: "idle"},
	}
	if last, err := repo.LastSyncedAt(); err == nil && last != nil {
		s.syncState.LastSyncedAt = last
	}
	return s
}

func (s *Service) ListPublic() ([]domain.Emoji, error) {
	return s.repo.ListPublic()
}

func (s *Service) ListAdmin() ([]domain.Emoji, domain.SyncState, []domain.SyncAccountOption, error) {
	emojis, err := s.repo.ListAdmin()
	if err != nil {
		return nil, domain.SyncState{}, nil, err
	}
	accounts, err := s.repo.ListSyncAccounts()
	if err != nil {
		return nil, domain.SyncState{}, nil, err
	}
	s.mu.Lock()
	state := s.syncState
	s.mu.Unlock()
	if state.LastSyncedAt == nil {
		if last, lErr := s.repo.LastSyncedAt(); lErr == nil && last != nil {
			state.LastSyncedAt = last
		}
	}
	return emojis, state, accounts, nil
}

func (s *Service) Update(id int64, input domain.UpdateEmojiInput, adminID string) (domain.Emoji, error) {
	return s.repo.Update(id, input, adminID, time.Now().UTC())
}

func (s *Service) CheckUsable(name string) (bool, string, error) {
	return s.repo.CheckUsable(name)
}

func (s *Service) ReadImage(id int64) ([]byte, string, error) {
	item, err := s.repo.GetByID(id)
	if err != nil {
		return nil, "", err
	}
	if item.ImagePath == "" || filepath.Base(item.ImagePath) != item.ImagePath || strings.Contains(item.ImagePath, "..") {
		return nil, "", os.ErrNotExist
	}
	data, err := os.ReadFile(filepath.Join(s.imageDir, item.ImagePath))
	if err != nil {
		return nil, "", err
	}
	contentType := http.DetectContentType(data)
	switch contentType {
	case "image/png", "image/webp", "image/gif", "image/jpeg":
	default:
		switch strings.ToLower(filepath.Ext(item.ImagePath)) {
		case ".webp":
			contentType = "image/webp"
		case ".png":
			contentType = "image/png"
		case ".gif":
			contentType = "image/gif"
		case ".jpg", ".jpeg":
			contentType = "image/jpeg"
		default:
			contentType = "application/octet-stream"
		}
	}
	return data, contentType, nil
}

func (s *Service) StartSync(adminID, requestedUID string) (domain.SyncState, error) {
	ownerID, uid, err := s.repo.ResolveSyncAccount(requestedUID)
	if err != nil {
		return domain.SyncState{}, ErrNoSyncAccount
	}
	storageState, err := s.credentials.StorageState(ownerID, uid)
	if err != nil || len(storageState) == 0 {
		return domain.SyncState{}, ErrNoSyncAccount
	}
	s.mu.Lock()
	if s.syncState.Status == "syncing" {
		s.mu.Unlock()
		return domain.SyncState{}, ErrSyncActive
	}
	now := time.Now().UTC()
	s.syncState = domain.SyncState{
		Status:       "syncing",
		DouyinUID:    uid,
		StartedAt:    &now,
		LastSyncedAt: s.syncState.LastSyncedAt,
	}
	snapshot := s.syncState
	s.mu.Unlock()

	go s.runSync(adminID, ownerID, uid, storageState)
	return snapshot, nil
}

func (s *Service) runSync(adminID, ownerID, uid string, storageState []byte) {
	s.coordinator.Lock()
	defer s.coordinator.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	browser := s.factory()
	defer browser.Close()

	if err := browser.Open(ctx, storageState, uid); err != nil {
		s.finishSyncFailed(adminID, ownerID, uid, "打开抖音聊天页失败: "+err.Error())
		return
	}
	if _, err := browser.WaitReady(ctx); err != nil {
		s.finishSyncFailed(adminID, ownerID, uid, "等待抖音聊天页就绪失败: "+err.Error())
		return
	}
	lister, ok := browser.(application.EmojiLister)
	if !ok {
		s.finishSyncFailed(adminID, ownerID, uid, "当前浏览器驱动不支持获取官方表情")
		return
	}
	rawItems, err := lister.ListOfficialEmojis(ctx)
	if err != nil {
		s.finishSyncFailed(adminID, ownerID, uid, "获取官方表情面板失败: "+err.Error())
		return
	}
	if len(rawItems) == 0 {
		s.finishSyncFailed(adminID, ownerID, uid, "表情面板返回为空，未修改现有表情库")
		return
	}

	existingPaths, _ := s.repo.ExistingImagePaths()
	if err = os.MkdirAll(s.imageDir, 0755); err != nil {
		log.Printf("official emoji cache dir create failed: %v", err)
	}
	urlCache := make(map[string]string, len(rawItems))
	synced := make([]domain.SyncedEmoji, 0, len(rawItems))
	for i, item := range rawItems {
		name := strings.TrimSpace(item.Name)
		if name == "" {
			continue
		}
		imagePath := existingPaths[name]
		if item.URL != "" {
			if cached, ok := urlCache[item.URL]; ok && cached != "" {
				imagePath = cached
			} else if saved, dlErr := s.downloadImage(ctx, item.URL); dlErr == nil && saved != "" {
				imagePath = saved
				urlCache[item.URL] = saved
			} else if dlErr != nil {
				log.Printf("download official emoji %q failed: %v", name, dlErr)
			}
		}
		synced = append(synced, domain.SyncedEmoji{
			Name:      name,
			ImagePath: imagePath,
			SourceURL: strings.TrimSpace(item.URL),
			Duplicate: item.Duplicate,
			SortOrder: i,
		})
	}
	now := time.Now().UTC()
	count, err := s.repo.SaveSync(synced, now)
	if err != nil {
		s.finishSyncFailed(adminID, ownerID, uid, "保存官方表情库失败: "+err.Error())
		return
	}
	_ = s.repo.AuditSync(adminID, ownerID, uid, count, "")
	s.mu.Lock()
	s.syncState = domain.SyncState{
		Status:       "succeeded",
		DouyinUID:    uid,
		SyncedCount:  count,
		StartedAt:    s.syncState.StartedAt,
		LastSyncedAt: &now,
	}
	s.mu.Unlock()
}

func (s *Service) finishSyncFailed(adminID, ownerID, uid, message string) {
	_ = s.repo.AuditSync(adminID, ownerID, uid, 0, message)
	s.mu.Lock()
	s.syncState.Status = "failed"
	s.syncState.Error = message
	s.syncState.DouyinUID = uid
	s.mu.Unlock()
}

func (s *Service) downloadImage(ctx context.Context, rawURL string) (string, error) {
	parsed, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || (parsed.Scheme != "https" && parsed.Scheme != "http") {
		return "", errors.New("unsupported emoji image url scheme")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, parsed.String(), nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0")
	resp, err := s.httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", errors.New("emoji image http status " + resp.Status)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxEmojiImageBytes+1))
	if err != nil {
		return "", err
	}
	if len(data) == 0 || len(data) > maxEmojiImageBytes {
		return "", errors.New("emoji image size out of bounds")
	}
	ext := imageExt(data, resp.Header.Get("Content-Type"), parsed.Path)
	if ext == "" {
		return "", errors.New("unsupported emoji image content type")
	}
	sum := sha256.Sum256(data)
	filename := hex.EncodeToString(sum[:12]) + ext
	dest := filepath.Join(s.imageDir, filename)
	if _, statErr := os.Stat(dest); statErr == nil {
		return filename, nil
	}
	tmp, err := os.CreateTemp(s.imageDir, "emoji-*.tmp")
	if err != nil {
		return "", err
	}
	tmpName := tmp.Name()
	if _, err = tmp.Write(data); err != nil {
		tmp.Close()
		_ = os.Remove(tmpName)
		return "", err
	}
	if err = tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return "", err
	}
	if err = os.Chmod(tmpName, 0644); err != nil {
		_ = os.Remove(tmpName)
		return "", err
	}
	if err = os.Rename(tmpName, dest); err != nil {
		_ = os.Remove(tmpName)
		return "", err
	}
	return filename, nil
}

func imageExt(data []byte, headerType, urlPath string) string {
	detected := http.DetectContentType(data)
	switch detected {
	case "image/png":
		return ".png"
	case "image/webp":
		return ".webp"
	case "image/gif":
		return ".gif"
	case "image/jpeg":
		return ".jpg"
	}
	ct := strings.ToLower(strings.TrimSpace(strings.Split(headerType, ";")[0]))
	switch ct {
	case "image/png":
		return ".png"
	case "image/webp":
		return ".webp"
	case "image/gif":
		return ".gif"
	case "image/jpeg":
		return ".jpg"
	}
	switch strings.ToLower(filepath.Ext(urlPath)) {
	case ".png", ".webp", ".gif", ".jpg", ".jpeg":
		if strings.EqualFold(filepath.Ext(urlPath), ".jpeg") {
			return ".jpg"
		}
		return strings.ToLower(filepath.Ext(urlPath))
	}
	return ""
}
