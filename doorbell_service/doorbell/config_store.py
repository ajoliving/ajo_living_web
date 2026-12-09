"""JSON 文件配置存储（无数据库）。"""
import json
import os

DEFAULT_WORK_MODE = 0
DEFAULT_RING_DURATION = 30


class ConfigStore:
    def __init__(self, path: str):
        self.path = path
        self.data = {"devices": {}, "assets": {}}
        self.load()

    def load(self):
        if os.path.exists(self.path):
            with open(self.path, "r", encoding="utf-8") as f:
                self.data = json.load(f)
        self.data.setdefault("devices", {})
        self.data.setdefault("assets", {})

    def save(self):
        d = os.path.dirname(self.path)
        if d:
            os.makedirs(d, exist_ok=True)
        tmp = self.path + ".tmp"
        with open(tmp, "w", encoding="utf-8") as f:
            json.dump(self.data, f, ensure_ascii=False, indent=2)
            f.flush()
            os.fsync(f.fileno())
        os.replace(tmp, self.path)

    def get_device(self, uuid: str) -> dict:
        """Return the device config with defaults applied.

        Read-only: does NOT create phantom entries in ``self.data["devices"]``.
        """
        dev = self.data["devices"].get(uuid, {})
        return {
            "work_mode": dev.get("work_mode", DEFAULT_WORK_MODE),
            "ring_duration": dev.get("ring_duration", DEFAULT_RING_DURATION),
        }

    def update_device(self, uuid: str, work_mode=None, ring_duration=None) -> dict:
        dev = self.data["devices"].setdefault(uuid, {})
        if work_mode is not None:
            dev["work_mode"] = int(work_mode)
        if ring_duration is not None:
            dev["ring_duration"] = int(ring_duration)
        self.save()
        return {
            "work_mode": dev.get("work_mode", DEFAULT_WORK_MODE),
            "ring_duration": dev.get("ring_duration", DEFAULT_RING_DURATION),
        }

    def set_asset(self, key: str, filename: str) -> None:
        self.data["assets"][key] = filename
        self.save()

    def get_asset(self, key: str, default=None):
        return self.data["assets"].get(key, default)
