"""Pull retry bounds and fault vocabularies, single-sourced."""

import errno

PULL_ATTEMPTS = 3

TRANSIENT_WORDS = (
    "timeout",
    "connect",
    "network",
    "protocol",
    "temporarily",
    "429",
    "503",
)

# The filesystem faults a retry cannot fix: the disk is full, the path is not
# writable, the mount is read-only, the file is gone.
PERMANENT_ERRNOS = frozenset(
    {
        errno.ENOSPC,
        errno.EACCES,
        errno.EPERM,
        errno.EROFS,
        errno.ENOENT,
    }
)
