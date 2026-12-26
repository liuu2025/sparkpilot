async () => {
  try {
    const key = Object.keys(window).find(name => name.startsWith('__VMOK_@pc-im/im:'));
    if (!key) return {error: 'im_container_unavailable'};
    const factory = await Promise.race([
      window[key].get('.'),
      new Promise((_, reject) => setTimeout(() => reject(new Error('timeout')), 4000))
    ]);
    const context = factory().Context.getInstance();
    const manager = context?.imSdkService?.conversationManager;
    const store = context?.store?.conversationStore;
    if (!manager || !store) return {error: 'im_context_unavailable'};
    const usersInfoStore = context.store?.usersInfoStore;
    const user = usersInfoStore?.curLoginUserInfo;

    // The SDK exposes the stable conversation identity used by automation, while
    // the rendered row contains the exact remark, nickname, or group name that
    // the user sees in Douyin. Join them in the browser and never infer a name
    // from an internal identifier.
    const visibleNames = new Map();
    for (const row of document.querySelectorAll('[data-e2e="conversation-item"]')) {
      const fiberKey = Object.keys(row).find(name => name.startsWith('__reactFiber$'));
      let fiber = fiberKey ? row[fiberKey] : null;
      let conversationID = '';
      for (let depth = 0; fiber && depth < 16; depth++, fiber = fiber.return) {
        const id = fiber.memoizedProps?.virtualItem?.id;
        if (id !== undefined && id !== null && String(id)) {
          conversationID = String(id);
          break;
        }
      }
      const title = row.querySelector('.conversationConversationItemtitle');
      const displayName = String(title?.textContent || '').trim();
      if (conversationID && displayName) visibleNames.set(conversationID, displayName);
    }

    const currentUID = String(user?.uid || '');
    const directInfo = item => {
      try {
        const participants = item?.getParticipantList?.() || item?.firstPageParticipant?.participants || [];
        const friend = participants.find(participant => String(participant?.userId || '') !== currentUID) || participants[0];
        const secUid = friend?.secUid ? String(friend.secUid) : '';
        const info = secUid ? usersInfoStore?.getUserBySecUid?.(secUid) : null;
        if (!info || typeof info.then === 'function') return { name: '', secUid };
        // Match Douyin's own rule: a user-defined remark wins; otherwise use
        // the friend's current nickname. IDs are never used as display names.
        const name = String(info.remark_name || '').trim() || String(info.nickname || '').trim();
        return { name, secUid };
      } catch {
        return { name: '', secUid: '' };
      }
    };

    const conversations = [];
    for (const item of manager.getAllConversationList()) {
      const conversationID = String(item?.id || '');
      if (!conversationID) continue;
      const conversationType = Number(item?.type || 0);
      const pinned = item?.isStickOnTop === true;
      const visibleName = visibleNames.get(conversationID) || '';
      const sdkName = String(item?.coreInfo?.name || '').trim();
      let displayName = visibleName || sdkName;
      let secUid = '';
      if (conversationType === 1) {
        const resolved = directInfo(item);
        secUid = resolved.secUid;
        if (resolved.name) {
          displayName = resolved.name;
        } else if (visibleName) {
          displayName = visibleName;
        }
      }
      const entry = {
        conversation_id: conversationID,
        short_id: String(item?.shortId || ''),
        conversation_type: conversationType,
        pinned,
        display_name: displayName
      };
      if (secUid) entry.sec_uid = secUid;
      if (conversationType === 2 && Number.isFinite(Number(item?.participantCount))) {
        entry.member_count = Number(item.participantCount);
      }
      conversations.push(entry);
    }
    return {
      account_uid: String(user?.uid || ''),
      conversations,
      sorted_ids: Array.isArray(store.sortedConversationIdList) ? store.sortedConversationIdList.map(String) : [],
      current_id: String(store.curConversationId || ''),
      loading: store.isLoading === true
    };
  } catch {
    return {error: 'im_state_read_failed'};
  }
}
