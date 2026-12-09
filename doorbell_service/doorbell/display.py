"""家庭显示屏 WebSocket 连接处理（/display 协议）。"""
import json
import logging
import uuid as uuidlib

import aiohttp

from doorbell import messages

log = logging.getLogger("display")


class DisplayConnection:
    def __init__(self, ws, server, store):
        self.ws = ws
        self.server = server
        self.store = store
        self.session_id = str(uuidlib.uuid4())

    async def send_json(self, obj):
        if not self.ws.closed:
            await self.ws.send_json(obj)

    async def send_bytes(self, data):
        if not self.ws.closed:
            await self.ws.send_bytes(data)

    async def run(self):
        try:
            cfg = self.server.get_config()
            conn = self.server.device
            device_info = {
                "uuid": conn.client_id if conn else "",
                "connected": conn is not None,
                "streaming": conn.streaming if conn else False,
                # 必须与 messages.display_device() 的字段保持一致：前端靠 low_cam
                # 决定是否把下视角挂成画中画。漏了这个字段，页面首次打开时
                # #video-low 会盖住 #video-img（两路都是 inset:0），要点一次
                # 接听/挂断触发广播才会恢复。
                "low_cam": conn.low_cam if conn else False,
            }
            await self.send_json(messages.display_hello(self.session_id, cfg, device_info))
            self.server.displays.add(self)
            async for msg in self.ws:
                if msg.type == aiohttp.WSMsgType.TEXT:
                    await self._handle_text(msg.data)
                elif msg.type == aiohttp.WSMsgType.BINARY:
                    await self.server.relay_display_audio(self, msg.data)
                elif msg.type == aiohttp.WSMsgType.ERROR:
                    break
        finally:
            await self.server.on_display_disconnected(self)

    async def _handle_text(self, text: str):
        try:
            obj = json.loads(text)
        except ValueError:
            return
        if not isinstance(obj, dict):
            return
        t = obj.get("type")
        if t == "wake":
            await self.server.on_display_wake(self, bool(obj.get("on", False)))
        elif t == "config":
            await self.server.on_display_config(self, obj.get("work_mode"), obj.get("ring_duration"))
        elif t == "list_recordings":
            await self.server.on_display_list_recordings(self)
