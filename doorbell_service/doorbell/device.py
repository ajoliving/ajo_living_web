"""ESP32 设备 WebSocket 连接处理（小智 /xiaozhi/v1/ 协议）。"""
import json
import logging
import uuid as uuidlib

import aiohttp

from doorbell import messages, protocol

log = logging.getLogger("device")


class DeviceConnection:
    def __init__(self, ws, device_id: str, client_id: str, server, store):
        self.ws = ws
        self.device_id = device_id
        self.client_id = client_id
        self.server = server
        self.store = store
        self.session_id = str(uuidlib.uuid4())
        self.streaming = False
        self.work_mode = 0
        self.ring_duration = 30
        self.low_cam = False

    async def send_json(self, obj):
        if not self.ws.closed:
            await self.ws.send_json(obj)

    async def send_bytes(self, data):
        # 与 DisplayConnection.send_bytes 命名一致；曾误写为 send_binary，
        # 导致 relay_display_audio 调 send_bytes 时 AttributeError 把显示屏连接弄崩。
        if not self.ws.closed:
            await self.ws.send_bytes(data)

    async def send_wake(self, on):
        await self.send_json(messages.doorbell_wake(on))

    async def send_config(self, work_mode, ring_duration):
        self.work_mode = work_mode
        self.ring_duration = ring_duration
        await self.send_json(messages.doorbell_config(work_mode, ring_duration))

    async def send_list_recordings(self):
        await self.send_json(messages.doorbell_list_recordings())

    async def run(self):
        try:
            self._copy_default_config()
            await self.send_json(messages.server_hello(self.session_id))
            dev = self.store.get_device(self.client_id)
            await self.send_config(dev["work_mode"], dev["ring_duration"])
            async for msg in self.ws:
                if msg.type == aiohttp.WSMsgType.BINARY:
                    await self._handle_binary(msg.data)
                elif msg.type == aiohttp.WSMsgType.TEXT:
                    await self._handle_text(msg.data)
                elif msg.type == aiohttp.WSMsgType.ERROR:
                    break
        finally:
            await self.server.on_device_disconnected(self)

    def _copy_default_config(self):
        """Seed this device's persisted entry from 'default' if it has never
        been seen and an offline-written default config exists."""
        devices = self.store.data.get("devices", {})
        if self.client_id not in devices and "default" in devices:
            default = devices["default"]
            self.store.update_device(
                self.client_id,
                default.get("work_mode"),
                default.get("ring_duration"),
            )

    async def _handle_binary(self, data: bytes):
        try:
            msg_type, _timestamp, payload = protocol.parse_binary(data)
        except ValueError:
            return
        if msg_type == protocol.AUDIO:
            await self.server.relay_device_audio(self, payload)
        elif msg_type == protocol.VIDEO:
            await self.server.relay_device_video(self, payload)
        elif msg_type == protocol.VIDEO_LOW:
            await self.server.relay_device_video_low(self, payload)

    async def _handle_text(self, text: str):
        try:
            obj = json.loads(text)
        except ValueError:
            return
        if not isinstance(obj, dict):
            return
        t = obj.get("type")
        if t == "doorbell":
            action = obj.get("action")
            if action == "trigger":
                await self.server.on_device_trigger(self)
            elif action == "status":
                self.work_mode = obj.get("work_mode", self.work_mode)
                self.ring_duration = obj.get("ring_duration", self.ring_duration)
                was = self.streaming
                self.streaming = bool(obj.get("streaming", False))
                was_low = self.low_cam
                self.low_cam = bool(obj.get("low_cam", False))
                if self.streaming != was:
                    await self.server.on_device_streaming_changed(self)
                elif self.low_cam != was_low:
                    await self.server.broadcast_device()
            elif action == "recordings_list":
                await self.server.on_device_recordings_list(
                    self, obj.get("files", []), obj.get("error"))
        elif t == "ping":
            await self.send_json({"type": "pong"})
