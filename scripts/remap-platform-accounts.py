#!/usr/bin/env python3
"""One-time helper to remap platform_users.account to random 4-digit numbers
using digits 12356789 (no 0 or 4), falling back to 5 digits if saturated.

Updates platform_users.account and the two redeemed_account text snapshot
columns (package_redemption_codes, quota_redemption_codes) inside a single
SQLite transaction, while leaving immutable admin_audit_log.details_json
untouched and writing a private mapping JSON when --map-out is provided.

Usage:
  python scripts/remap-platform-accounts.py --db path/to/app.sqlite --dry-run
  python scripts/remap-platform-accounts.py --db path/to/app.sqlite --apply --map-out _private/ops/account-remap.json
"""

from __future__ import annotations

import argparse
import json
import secrets
import shutil
import sqlite3
import sys
import time
from pathlib import Path

LUCKY_DIGITS = "12356789"


def is_target_format(account: str) -> bool:
    return len(account) in (4, 5) and all(ch in LUCKY_DIGITS for ch in account)


def allocate_account(used: set[str]) -> str:
    for length in (4, 5, 6):
        attempts = 200 if length == 4 else 500
        for _ in range(attempts):
            candidate = "".join(secrets.choice(LUCKY_DIGITS) for _ in range(length))
            if candidate not in used:
                used.add(candidate)
                return candidate
    raise RuntimeError("failed to allocate unique account number")


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--db", required=True, help="Path to SQLite database file")
    mode = parser.add_mutually_exclusive_group(required=True)
    mode.add_argument("--dry-run", action="store_true", help="Preview mapping without modifying DB")
    mode.add_argument("--apply", action="store_true", help="Apply mapping inside a transaction")
    parser.add_argument("--all", action="store_true", help="Remap all accounts, including ones already 4/5-digit lucky format")
    parser.add_argument("--backup", help="Optional backup path before --apply (defaults to <db>.pre-remap.<ts>.bak)")
    parser.add_argument("--map-out", help="Optional path to save private old->new JSON mapping")
    args = parser.parse_args()

    db_path = Path(args.db).resolve()
    if not db_path.is_file():
        print(f"ERROR: DB not found: {db_path}", file=sys.stderr)
        return 1

    conn = sqlite3.connect(str(db_path))
    conn.isolation_level = None
    try:
        rows = conn.execute(
            "SELECT id, account, role FROM platform_users ORDER BY created_seq ASC"
        ).fetchall()
        used = {acct for _, acct, _ in rows}
        mappings = []
        for user_id, old_account, role in rows:
            if not args.all and is_target_format(old_account):
                continue
            new_account = allocate_account(used)
            mappings.append(
                {"user_id": user_id, "role": role, "old_account": old_account, "new_account": new_account}
            )

        if not mappings:
            print("No accounts need remapping.")
            return 0

        print(f"Planned remap ({len(mappings)} account(s)):")
        for m in mappings:
            print(f"  [{m['role']}] {m['old_account']} -> {m['new_account']}")

        if args.dry_run:
            print("DRY-RUN complete. Database was not modified.")
            return 0

        backup_path = Path(args.backup) if args.backup else db_path.with_name(f"{db_path.name}.pre-remap.{int(time.time())}.bak")
        backup_path.parent.mkdir(parents=True, exist_ok=True)
        shutil.copy2(db_path, backup_path)
        print(f"Backup created: {backup_path}")

        now_ms = int(time.time() * 1000)
        tables = {
            r[0]
            for r in conn.execute("SELECT name FROM sqlite_master WHERE type='table'").fetchall()
        }
        conn.execute("BEGIN IMMEDIATE")
        try:
            # First move to temporary unique placeholders to avoid transient UNIQUE collisions
            # if a newly generated code happens to match another account's old code.
            for idx, m in enumerate(mappings):
                conn.execute(
                    "UPDATE platform_users SET account=? WHERE id=?",
                    (f"__remap_tmp_{idx}_{now_ms}__", m["user_id"]),
                )
            for m in mappings:
                conn.execute(
                    "UPDATE platform_users SET account=? WHERE id=?",
                    (m["new_account"], m["user_id"]),
                )
                if "package_redemption_codes" in tables:
                    conn.execute(
                        "UPDATE package_redemption_codes SET redeemed_account=? WHERE redeemed_by=?",
                        (m["new_account"], m["user_id"]),
                    )
                if "quota_redemption_codes" in tables:
                    conn.execute(
                        "UPDATE quota_redemption_codes SET redeemed_account=? WHERE redeemed_by=?",
                        (m["new_account"], m["user_id"]),
                    )
            if "admin_audit_log" in tables:
                admin_row = conn.execute(
                    "SELECT id FROM platform_users WHERE role='admin' ORDER BY created_seq ASC LIMIT 1"
                ).fetchone()
                if admin_row:
                    conn.execute(
                        "INSERT INTO admin_audit_log(admin_user_id,action,details_json,created_at) VALUES(?,?,?,?)",
                        (
                            admin_row[0],
                            "remap_platform_accounts",
                            json.dumps({"count": len(mappings)}, ensure_ascii=False),
                            now_ms,
                        ),
                    )
            conn.execute("COMMIT")
        except Exception:
            conn.execute("ROLLBACK")
            raise

        if args.map_out:
            out_path = Path(args.map_out)
            out_path.parent.mkdir(parents=True, exist_ok=True)
            out_path.write_text(json.dumps(mappings, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
            print(f"Mapping saved: {out_path}")

        print("APPLY complete.")
        return 0
    finally:
        conn.close()


if __name__ == "__main__":
    raise SystemExit(main())
