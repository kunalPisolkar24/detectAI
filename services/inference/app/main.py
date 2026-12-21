"""The process entry point."""

import asyncio

from .boot import run
from .observability.logger import configure_logging

# Early JSON logger at INFO with blank identity; assembly re-configures
# with the resolved level and identity before anything serves.
configure_logging()


def main() -> None:
    asyncio.run(run())


if __name__ == "__main__":
    main()
