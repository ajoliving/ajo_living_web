"""门铃服务核心：设备/显示屏会话注册、音视频双向转发、控制信号、录制控制。"""
import asyncio
import logging
import os

from doorbell import protocol, messages
from doorbell.recorder import Recorder

log = logging.getLogger("doorbell.server")

# 单个显示屏写入的最长等待时间（秒）。超过即视为僵尸连接丢弃。
#
# 必须设上限：广播是从**设备读取循环**里 await 出去的，浏览器标签页被杀/
# 笔记本休眠/网络中断时，TCP 可能既没有 FIN 也没有 RST，`ws.send_bytes`
# 会一直挂着，把设备读取循环一起堵死 → 收不到 PING、发不出 PONG → 约 1 分钟
# 后设备 WS 被判超时断开，表现为"关掉网页后门铃掉线"。
DISPLAY_SEND_TIMEOUT = 2.0


class DoorbellServer:
    def __init__(self, store, recordings_dir: str):
        self.store = store
        self.recorder = Recorder(recordings_dir)
        self.device = None            # 单个 ESP32 设备连接（工程验证）
        self.displays = set()

    async def _send_to_display(self, display, coro):
        """Send to one display, dropping it on ANY error or on timeout.

        A browser tab closing (ConnectionResetError / half-open TCP) must not
        propagate up into the device WS handler. The per-send try/except is the
        real protection — the ``if not ws.closed`` guard in the connection
        classes is TOCTOU-racy and cannot be relied on.

        超时同样算失败：半开连接不会抛异常，只会永远等下去（见模块顶部注释）。
        """
        try:
            await asyncio.wait_for(coro, timeout=DISPLAY_SEND_TIMEOUT)
        except Exception:
            self.displays.discard(display)

    async def _send_to_all_displays(self, coro_factory):
        for d in list(self.displays):
            await self._send_to_display(d, coro_factory(d))

    # ---- 设备连接生命周期 ----
    async def on_device_connected(self, conn):
        self.device = conn
        await self.broadcast_device()
        await self.broadcast_config()

    async def on_device_disconnected(self, conn):
        if self.device is conn:
            self.device = None
        await self.recorder.stop()
        await self.broadcast_device()

    async def on_device_trigger(self, conn):
        await self._send_to_all_displays(lambda d: d.send_json(messages.display_trigger()))

    async def on_device_streaming_changed(self, conn):
        if conn.streaming:
            if os.environ.get("DOORBELL_PUBLIC_DEMO") != "1":
                self.recorder.start(conn.client_id)
        else:
            await self.recorder.stop()
        await self.broadcast_device()

    # ---- 音视频转发 ----
    async def relay_device_audio(self, conn, payload: bytes):
        self.recorder.add_audio(payload)
        frame = protocol.build_display_frame(protocol.TAG_AUDIO, payload)
        await self._send_to_all_displays(lambda d: d.send_bytes(frame))

    async def relay_device_video(self, conn, payload: bytes):
        self.recorder.add_video(payload)
        frame = protocol.build_display_frame(protocol.TAG_VIDEO, payload)
        await self._send_to_all_displays(lambda d: d.send_bytes(frame))

    async def relay_device_video_low(self, conn, payload: bytes):
        # 下视角只转发给显示屏，不进服务器端 MP4 录制（服务器录制保持单路前视，
        # 下视角由门铃本机录进 SD 卡：<时间>_low.avi）
        frame = protocol.build_display_frame(protocol.TAG_VIDEO_LOW, payload)
        await self._send_to_all_displays(lambda d: d.send_bytes(frame))

    async def relay_display_audio(self, conn, payload: bytes):
        if self.device is None:
            return
        try:
            await self.device.send_bytes(protocol.build_binary(protocol.AUDIO, payload))
        except Exception:
            # 设备侧发送失败（如对端半关闭）不能让显示屏连接一起崩：
            # 记日志即可，设备自身的断线重连会清理连接。
            log.warning("relay_display_audio: failed to send mic audio to device")

    # ---- 显示屏事件 ----
    async def on_display_disconnected(self, conn):
        self.displays.discard(conn)

    async def on_display_wake(self, conn, on: bool):
        if self.device is not None:
            await self.device.send_wake(on)
        if conn is not None and conn not in self.displays:
            await self._send_to_display(conn, conn.send_json(self._device_message()))
        await self.broadcast_device()

    async def on_display_config(self, conn, work_mode, ring_duration):
        await self.apply_config(work_mode, ring_duration)

    async def on_display_list_recordings(self, conn):
        # 前端查询 SD 已录制文件：转给门铃；门铃离线则立即回错误，避免前端空等。
        if self.device is None:
            log.warning("display requested recordings but device is offline")
            await self._send_to_display(
                conn, conn.send_json(messages.display_recordings_list([], error="device offline")))
            return
        log.info("display requested recordings -> forwarding to device")
        await self.device.send_list_recordings()

    async def on_device_recordings_list(self, conn, files, error):
        log.info("device returned %d recordings (error=%s) -> broadcasting to %d display(s)",
                 len(files), error, len(self.displays))
        await self._send_to_all_displays(
            lambda d: d.send_json(messages.display_recordings_list(files, error)))

    # ---- 广播 ----
    def _device_message(self) -> dict:
        conn = self.device
        uuid = conn.client_id if conn else ""
        low_cam = conn.low_cam if conn is not None else False
        return messages.display_device(uuid, conn is not None,
                                       conn.streaming if conn else False, low_cam)

    async def broadcast_device(self):
        msg = self._device_message()
        await self._send_to_all_displays(lambda d: d.send_json(msg))

    async def broadcast_config(self):
        cfg = self.get_config()
        msg = messages.display_config(cfg["work_mode"], cfg["ring_duration"])
        await self._send_to_all_displays(lambda d: d.send_json(msg))

    # ---- 配置 ----
    def get_config(self) -> dict:
        # Read persisted config, never the device's in-memory defaults (which
        # are stale 0/30 before conn.run() loads the stored values).
        key = self.device.client_id if self.device else "default"
        dev = self.store.get_device(key)
        cfg = {"work_mode": dev["work_mode"], "ring_duration": dev["ring_duration"]}
        # Asset URLs the display browser should use. Defaults point at the
        # bundled files in web/assets/.
        bg = self.store.get_asset("background")
        knock = self.store.get_asset("knock")
        cfg["assets"] = {
            "background": f"/assets/{bg}" if bg else "/assets/bkg.png",
            "knock": f"/assets/{knock}" if knock else "/assets/knock.wav",
        }
        return cfg

    async def apply_config(self, work_mode, ring_duration) -> dict:
        key = self.device.client_id if self.device else "default"
        dev = self.store.update_device(key, work_mode, ring_duration)
        if self.device is not None:
            await self.device.send_config(dev["work_mode"], dev["ring_duration"])
        await self.broadcast_config()
        return dev
