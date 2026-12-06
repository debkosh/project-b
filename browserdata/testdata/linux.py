"""Chrome's saved passwords as Linux seals them, for testdata/linux; make.sh runs it.

    python3 -I linux.py <folder>

Login Data has one login sealed "v10", under the word "peanuts", as a browser with no Secret
Service seals it, and two sealed "v11", under the Secret Service's "Chrome Safe Storage",
here "test-secret-service": PBKDF2-SHA1 with "saltysalt", one round, then AES-128-CBC with
an IV of sixteen spaces. The tests copy testdata/home's profiles into Linux's folders and
put this file in Chrome's.
"""

import hashlib
import os
import sqlite3
import subprocess
import sys


def sealed(tag, secret, password):
    key = hashlib.pbkdf2_hmac("sha1", secret, b"saltysalt", 1, 16)
    out = subprocess.run(["openssl", "enc", "-aes-128-cbc", "-K", key.hex(), "-iv", (b" " * 16).hex()], input=password.encode(), capture_output=True, check=True).stdout
    return tag + out


path = os.path.join(sys.argv[1], "Login Data")
if os.path.exists(path):
    os.remove(path)
db = sqlite3.connect(path)
db.execute(
    "CREATE TABLE logins (origin_url VARCHAR NOT NULL, action_url VARCHAR, username_value VARCHAR, password_value BLOB, "
    "signon_realm VARCHAR NOT NULL, date_created INTEGER NOT NULL, blacklisted_by_user INTEGER NOT NULL, scheme INTEGER NOT NULL, "
    "date_last_used INTEGER NOT NULL DEFAULT 0, federation_url VARCHAR)"
)
db.executemany("INSERT INTO logins VALUES (?, '', ?, ?, ?, 13370000000000000, 0, 0, 13370100000000000, NULL)", [
    ("https://example.com/login", "alice", sealed(b"v10", b"peanuts", "s3cret!"), "https://example.com/"),
    ("https://example.org/", "bob", sealed(b"v11", b"test-secret-service", "hunter2"), "https://example.org/"),
    ("https://example.net/", "gita", sealed(b"v11", b"test-secret-service", "tr0ub4dor"), "https://example.net/"),
])
db.commit()
db.close()
