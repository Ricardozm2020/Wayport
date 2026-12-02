#!/usr/bin/env python3
"""Run the embedded protocol tester against a synthetic Dify server on loopback."""
import argparse
import os
from pathlib import Path
import tempfile
import threading

from acceptance import Run


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--binary", type=Path, required=True)
    parser.add_argument("--port", type=int, help="local gateway port (default: an available port)")
    args = parser.parse_args()
    with tempfile.TemporaryDirectory(prefix="wayport-lab-") as tmp:
        root = Path(tmp)
        run = Run(args.binary, root)
        run.up.history_user = "wayport-test"
        if args.port:
            run.port = args.port
        for name, value in [("admin.key", run.admin), ("consumer.key", run.consumer)]:
            path = root / name
            with os.fdopen(os.open(path, os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600), "w") as key:
                key.write(value)
        with run.running():
            print(f"Protocol lab (synthetic Dify): http://127.0.0.1:{run.port}/ui/#/playground", flush=True)
            print(f"Admin key: {root / 'admin.key'}\nConsumer key: {root / 'consumer.key'}", flush=True)
            try:
                threading.Event().wait()
            except KeyboardInterrupt:
                pass


if __name__ == "__main__":
    main()
