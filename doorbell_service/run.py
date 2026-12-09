"""门铃后端入口：python run.py [--host 0.0.0.0] [--port 8000]"""
import argparse
import logging
import os

from aiohttp import web

from doorbell import app as appmod
from doorbell.config_store import ConfigStore

BASE_DIR = os.path.dirname(os.path.abspath(__file__))
DATA_DIR = os.path.join(BASE_DIR, "data")
RECORDINGS_DIR = os.path.join(DATA_DIR, "recordings")


def main():
    parser = argparse.ArgumentParser(description="doorbell server")
    parser.add_argument("--host", default="0.0.0.0")
    parser.add_argument("--port", type=int, default=8000)
    args = parser.parse_args()

    # 显式配置日志：默认 INFO 只属于门铃相关 logger，压掉 aiohttp 访问日志噪声
    logging.basicConfig(level=logging.INFO, format="%(asctime)s %(name)s %(levelname)s %(message)s")
    logging.getLogger("aiohttp.access").setLevel(logging.WARNING)

    store = ConfigStore(os.path.join(DATA_DIR, "config.json"))
    app = appmod.create_app(store, RECORDINGS_DIR)
    web.run_app(app, host=args.host, port=args.port)


if __name__ == "__main__":
    main()
