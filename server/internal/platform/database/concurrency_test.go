package database

import (
	"path/filepath"
	"sync"
	"testing"
)

func TestOpenUsesImmediateTransactionsAcrossConcurrentHandles(t *testing.T) {
	path := filepath.Join(t.TempDir(), "app.sqlite")
	dbA, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer dbA.Close()
	dbB, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer dbB.Close()

	if _, err = dbA.Exec(`CREATE TABLE IF NOT EXISTS tx_race_check(id INTEGER PRIMARY KEY, val INTEGER)`); err != nil {
		t.Fatal(err)
	}
	if _, err = dbA.Exec(`INSERT INTO tx_race_check(id, val) VALUES(1, 0)`); err != nil {
		t.Fatal(err)
	}

	const iterations = 25
	errCh := make(chan error, 2)
	var wg sync.WaitGroup
	for worker := 0; worker < 2; worker++ {
		wg.Add(1)
		db := dbA
		if worker == 1 {
			db = dbB
		}
		go func() {
			defer wg.Done()
			for i := 0; i < iterations; i++ {
				tx, txErr := db.Begin()
				if txErr != nil {
					errCh <- txErr
					return
				}
				var current int
				if scanErr := tx.QueryRow(`SELECT val FROM tx_race_check WHERE id=1`).Scan(&current); scanErr != nil {
					_ = tx.Rollback()
					errCh <- scanErr
					return
				}
				if _, execErr := tx.Exec(`UPDATE tx_race_check SET val=? WHERE id=1`, current+1); execErr != nil {
					_ = tx.Rollback()
					errCh <- execErr
					return
				}
				if commitErr := tx.Commit(); commitErr != nil {
					errCh <- commitErr
					return
				}
			}
		}()
	}
	wg.Wait()
	close(errCh)
	for e := range errCh {
		t.Fatalf("concurrent read-then-write tx failed: %v", e)
	}
	var total int
	if err = dbA.QueryRow(`SELECT val FROM tx_race_check WHERE id=1`).Scan(&total); err != nil {
		t.Fatal(err)
	}
	if total != iterations*2 {
		t.Fatalf("val=%d, want %d", total, iterations*2)
	}
}
