"""Run the embedded server and treat the parent's stdin pipe as its lifetime."""

import argparse
import sys
import threading

import uvicorn


def main() -> None:
    parser = argparse.ArgumentParser()
    parser.add_argument("--port", type=int, required=True)
    args = parser.parse_args()
    server = uvicorn.Server(uvicorn.Config(
        "app.main:app",
        host="127.0.0.1",
        port=args.port,
        timeout_graceful_shutdown=4,
    ))

    def wait_for_parent() -> None:
        sys.stdin.buffer.read(1)
        server.should_exit = True

    threading.Thread(target=wait_for_parent, daemon=True).start()
    server.run()


if __name__ == "__main__":
    main()
