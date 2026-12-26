async (secUids) => {
  try {
    if (!Array.isArray(secUids) || secUids.length === 0) return {};
    const key = Object.keys(window).find(name => name.startsWith('__VMOK_@pc-im/im:'));
    if (!key) return {};
    const factory = await Promise.race([
      window[key].get('.'),
      new Promise((_, reject) => setTimeout(() => reject(new Error('timeout')), 4000))
    ]);
    const context = factory().Context.getInstance();
    const usersInfoStore = context?.store?.usersInfoStore;
    if (!usersInfoStore || typeof usersInfoStore.getUserBySecUidAsync !== 'function') return {};

    const resolved = {};
    const chunkSize = 15;
    for (let offset = 0; offset < secUids.length; offset += chunkSize) {
      const chunk = secUids.slice(offset, offset + chunkSize);
      await Promise.all(chunk.map(async secUid => {
        if (!secUid) return;
        try {
          const info = await Promise.race([
            usersInfoStore.getUserBySecUidAsync(secUid),
            new Promise((_, reject) => setTimeout(() => reject(new Error('timeout')), 10000))
          ]);
          const name = String(info?.remark_name || '').trim() || String(info?.nickname || '').trim();
          if (name) resolved[secUid] = name;
        } catch {}
      }));
    }
    return resolved;
  } catch {
    return {};
  }
}
