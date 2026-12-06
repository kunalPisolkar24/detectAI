"""The process entry point."""

import asyncio
import logging

from .boot import run

# Stdout is the baseline level until the plane resolves; the seeded knob follows.
logging.basicConfig(level=logging.INFO)


def main() -> None:
    asyncio.run(run())


if __name__ == "__main__":
    main()
