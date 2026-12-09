#!/usr/bin/env python3
"""无硬件的门铃设备模拟器（替代 chd_xiaozhi_ilock2）。

它按现有 `/xiaozhi/v1/` 设备协议连接 doorbell-server，并持续推送两路
**真实可解码的 JPEG**：

    type=2  前视摄像头（蓝色画面，标注 FRONT CAMERA）
    type=3  下视摄像头（橙色画面，标注 LOW CAMERA）

网页显示屏会显示前视主画面 + 右下角下视角画中画，便于前后端在无 ESP32
硬件时联调视频、画中画、接听/挂断、配置下发等流程。

不发送音频帧（网页端为静音；仅用于视频联调）。按下 Enter 可触发门铃。

安装依赖：
    pip install aiohttp pillow

运行：
    python scripts/device_sim.py
    python scripts/device_sim.py --url ws://<后端IP>:8000/xiaozhi/v1/
    python scripts/device_sim.py --duration 10 --trigger-on-start
"""
from __future__ import annotations

import argparse
import asyncio
import io
import json
import os
import struct
import sys
import time
from datetime import datetime
from pathlib import Path

try:
    import aiohttp
except ImportError:  # pragma: no cover - 友好提示
    sys.exit("缺少 aiohttp：请先执行 pip install aiohttp pillow")

try:
    from PIL import Image, ImageDraw, ImageFont
except ImportError:  # pragma: no cover - 友好提示
    sys.exit("缺少 Pillow：请先执行 pip install aiohttp pillow")


# 小智 v2 帧头：version(H) type(H) reserved(I) timestamp(I) payload_size(I)
V2_HEADER = struct.Struct(">HHIII")
TYPE_AUDIO = 0
TYPE_VIDEO = 2       # 前视
TYPE_VIDEO_LOW = 3   # 下视

WIDTH, HEIGHT = 480, 320
FRONT_BG = (18, 38, 86)
LOW_BG = (96, 44, 16)
FRONT_ACCENT = (0, 220, 140)
LOW_ACCENT = (255, 190, 0)

_fonts: dict[int, ImageFont.ImageFont] = {}


def _font(size: int) -> ImageFont.ImageFont:
    """加载一个尽量大的字体；找不到矢量字体时退回 Pillow 默认字体。"""
    if size in _fonts:
        return _fonts[size]
    candidates = [
        "/usr/share/fonts/truetype/dejavu/DejaVuSans-Bold.ttf",
        "/usr/share/fonts/truetype/liberation/LiberationSans-Bold.ttf",
        "/System/Library/Fonts/Supplemental/Arial Bold.ttf",
        "C:/Windows/Fonts/arialbd.ttf",
    ]
    font = None
    for path in candidates:
        if Path(path).exists():
            try:
                font = ImageFont.truetype(path, size)
                break
            except OSError:
                pass
    if font is None:
        try:
            font = ImageFont.load_default(size=size)  # Pillow >= 10.1
        except TypeError:
            font = ImageFont.load_default()
    _fonts[size] = font
    return font


def make_jpeg(kind: str, index: int, quality: int) -> bytes:
    """生成一帧带明显标识的 JPEG。kind = FRONT / LOW。"""
    is_front = kind == "FRONT"
    bg = FRONT_BG if is_front else LOW_BG
    accent = FRONT_ACCENT if is_front else LOW_ACCENT

    img = Image.new("RGB", (WIDTH, HEIGHT), bg)
    draw = ImageDraw.Draw(img)

    # 网格，让画面看起来在变化
    grid = tuple(min(255, c + 20) for c in bg)
    for x in range(0, WIDTH, 40):
        draw.line((x, 0, x, HEIGHT), fill=grid, width=1)
    for y in range(0, HEIGHT, 40):
        draw.line((0, y, WIDTH, y), fill=grid, width=1)

    # 移动色块：证明是实时流而不是静态图
    x = int((time.monotonic() * 90) % (WIDTH - 80))
    draw.rectangle((x, HEIGHT - 56, x + 80, HEIGHT - 26), fill=accent)

    # 摄像头标识：网页主画面/画中画能一眼区分
    draw.text((22, 16), f"{kind} CAMERA", font=_font(42), fill=(255, 255, 255))
    draw.text((22, 78), "SIMULATED DEVICE", font=_font(22), fill=(210, 220, 235))
    draw.text((22, 116), f"frame {index:06d}", font=_font(26), fill=accent)
    draw.text(
        (22, 156),
        datetime.now().strftime("%Y-%m-%d %H:%M:%S.%f")[:-3],
        font=_font(20),
        fill=(230, 230, 230),
    )
    draw.text((22, HEIGHT - 42), f"{WIDTH}x{HEIGHT} @ 5fps (sim)", font=_font(18),
              fill=(200, 200, 200))
    draw.rectangle((0, 0, WIDTH - 1, HEIGHT - 1), outline=accent, width=6)

    buf = io.BytesIO()
    img.save(buf, format="JPEG", quality=quality)
    return buf.getvalue()


def v2_frame(msg_type: int, payload: bytes) -> bytes:
    return V2_HEADER.pack(2, msg_type, 0, 0, len(payload)) + payload


class Simulator:
    def __init__(self, args: argparse.Namespace):
        self.args = args
        self.work_mode = 0
        self.ring_duration = 30
        self.low_cam = not args.no_low
        self.streaming = True
        self.frames = 0
        self.ws: aiohttp.ClientWebSocketResponse | None = None
        self.stop = asyncio.Event()

    async def send_json(self, obj: dict) -> None:
        if self.ws is not None and not self.ws.closed:
            await self.ws.send_json(obj)

    async def send_status(self) -> None:
        await self.send_json({
            "type": "doorbell",
            "action": "status",
            "work_mode": self.work_mode,
            "ring_duration": self.ring_duration,
            "streaming": self.streaming,
            "low_cam": self.low_cam,
        })

    async def trigger(self, reason: str = "manual") -> None:
        print(f"[sim] trigger ({reason})")
        if self.args.respect_wake and not self.streaming:
            self.streaming = True
            await self.send_status()
        await self.send_json({"type": "doorbell", "action": "trigger"})

    # ---- 接收后端消息 ----
    async def receive_loop(self) -> None:
        assert self.ws is not None
        try:
            async for msg in self.ws:
                if msg.type == aiohttp.WSMsgType.TEXT:
                    self.handle_text(msg.data)
                elif msg.type == aiohttp.WSMsgType.BINARY:
                    # 显示屏麦克风上行的音频；模拟器不需要处理
                    pass
                elif msg.type in (aiohttp.WSMsgType.CLOSED, aiohttp.WSMsgType.ERROR):
                    break
        finally:
            print("[sim] connection closed")
            self.stop.set()

    def handle_text(self, text: str) -> None:
        try:
            obj = json.loads(text)
        except ValueError:
            return
        if not isinstance(obj, dict):
            return

        msg_type = obj.get("type")
        if msg_type == "hello":
            print(f"[sim] server hello (session_id={obj.get('session_id', '?')})")
            return
        if msg_type == "ping":
            asyncio.create_task(self.send_json({"type": "pong"}))
            return
        if msg_type != "doorbell":
            return

        action = obj.get("action")
        if action == "config":
            self.work_mode = int(obj.get("work_mode", self.work_mode))
            self.ring_duration = int(obj.get("ring_duration", self.ring_duration))
            print(f"[sim] config: work_mode={self.work_mode} "
                  f"ring_duration={self.ring_duration}")
            asyncio.create_task(self.send_status())
        elif action == "wake":
            on = bool(obj.get("on"))
            print(f"[sim] wake on={on}")
            if self.args.respect_wake:
                # 仅在显式要求时模拟真实设备：wake off 时停流
                self.streaming = on
                asyncio.create_task(self.send_status())
        elif action == "list_recordings":
            now = datetime.now().strftime("%Y%m%d")
            files = [
                {"path": f"/SIM/{now}/{i:06d}.AVI", "size": 100000 + i * 12345}
                for i in range(3)
            ]
            print(f"[sim] list_recordings -> {len(files)} sample files")
            asyncio.create_task(self.send_json({
                "type": "doorbell",
                "action": "recordings_list",
                "files": files,
            }))

    # ---- 发送视频流 ----
    async def stream_loop(self) -> None:
        assert self.ws is not None
        index = 0
        interval = 1.0 / max(self.args.fps, 0.2)
        while not self.stop.is_set():
            if self.streaming:
                front = make_jpeg("FRONT", index, self.args.quality)
                await self.ws.send_bytes(v2_frame(TYPE_VIDEO, front))
                if self.low_cam:
                    low = make_jpeg("LOW", index, self.args.quality)
                    await self.ws.send_bytes(v2_frame(TYPE_VIDEO_LOW, low))
                self.frames += 1
                if self.frames == 1 or self.frames % 25 == 0:
                    print(f"[sim] sent {self.frames} frame pair(s)  "
                          f"front={len(front)}B  low={'on' if self.low_cam else 'off'}")
            await asyncio.sleep(interval)
            index += 1

    async def status_loop(self) -> None:
        while not self.stop.is_set():
            await self.send_status()
            await asyncio.sleep(max(self.args.status_interval, 1.0))

    async def trigger_loop(self) -> None:
        if self.args.trigger_on_start:
            await asyncio.sleep(1.0)
            if not self.stop.is_set():
                await self.trigger("start")
        if self.args.trigger_every > 0:
            while not self.stop.is_set():
                await asyncio.sleep(self.args.trigger_every)
                if not self.stop.is_set():
                    await self.trigger("periodic")

    async def stdin_loop(self) -> None:
        if not sys.stdin.isatty() or self.args.duration > 0:
            return
        print("[sim] 按 Enter 触发门铃；输入 q + Enter 退出")
        while not self.stop.is_set():
            line = await asyncio.to_thread(sys.stdin.readline)
            if not line or line.strip().lower() in ("q", "quit", "exit"):
                break
            await self.trigger("stdin")
        self.stop.set()

    async def _stop_after(self, seconds: float) -> None:
        await asyncio.sleep(seconds)
        print(f"[sim] duration reached ({seconds:g}s)")
        self.stop.set()

    async def run(self) -> None:
        headers = {
            "Device-Id": self.args.device_id,
            "Client-Id": self.args.client_id,
            "Protocol-Version": "2",
        }
        secret = os.environ.get("DOORBELL_DEVICE_SECRET", "")
        if secret:
            headers["Authorization"] = "Bearer " + secret
        async with aiohttp.ClientSession() as session:
            async with session.ws_connect(
                self.args.url,
                headers=headers,
                heartbeat=30,
                max_msg_size=4 * 1024 * 1024,
            ) as ws:
                self.ws = ws
                print(f"[sim] connected: {self.args.url}")
                print(f"[sim] Device-Id={self.args.device_id}  "
                      f"Client-Id={self.args.client_id}  low_cam={self.low_cam}")

                # 设备侧 hello（后端当前不解析业务字段，仅保持与真实设备一致）
                await self.send_json({
                    "type": "hello",
                    "version": 2,
                    "transport": "websocket",
                    "audio_params": {
                        "format": "opus",
                        "sample_rate": 16000,
                        "channels": 1,
                        "frame_duration": 60,
                    },
                    "features": {"video": True, "low_cam": self.low_cam},
                })

                tasks = [
                    asyncio.create_task(self.receive_loop()),
                    asyncio.create_task(self.stream_loop()),
                    asyncio.create_task(self.status_loop()),
                    asyncio.create_task(self.trigger_loop()),
                    asyncio.create_task(self.stdin_loop()),
                ]
                if self.args.duration > 0:
                    tasks.append(asyncio.create_task(self._stop_after(self.args.duration)))

                try:
                    await self.stop.wait()
                finally:
                    for task in tasks:
                        task.cancel()
                    await asyncio.gather(*tasks, return_exceptions=True)

        print("[sim] stopped")


def parse_args() -> argparse.Namespace:
    parser = argparse.ArgumentParser(
        description="无硬件门铃模拟器：推送两路可区分的前视/下视 JPEG 视频流",
    )
    parser.add_argument(
        "--url",
        default="ws://127.0.0.1:8000/xiaozhi/v1/",
        help="doorbell-server 设备 WebSocket 地址",
    )
    parser.add_argument("--device-id", default="mac-sim", help="Device-Id 头（MAC）")
    parser.add_argument("--client-id", default="uuid-sim", help="Client-Id 头（设备 UUID）")
    parser.add_argument("--fps", type=float, default=5.0, help="两路视频帧率，默认 5")
    parser.add_argument("--quality", type=int, default=75, help="JPEG 质量，默认 75")
    parser.add_argument("--no-low", action="store_true", help="不推送下视角（只推前视）")
    parser.add_argument("--trigger-on-start", action="store_true", help="连接 1 秒后自动触发一次门铃")
    parser.add_argument("--trigger-every", type=float, default=0, help="每隔 N 秒自动触发；0 表示不触发")
    parser.add_argument("--duration", type=float, default=0, help="运行 N 秒后自动退出；0 表示一直运行")
    parser.add_argument("--status-interval", type=float, default=10, help="状态上报间隔（秒）")
    parser.add_argument(
        "--respect-wake",
        action="store_true",
        help="模拟真实按键模式：收到 wake off 时停止推流（默认始终推流，方便联调）",
    )
    return parser.parse_args()


def main() -> None:
    args = parse_args()
    try:
        asyncio.run(Simulator(args).run())
    except KeyboardInterrupt:
        print("\n[sim] interrupted")
    except aiohttp.ClientError as exc:
        sys.exit(f"[sim] 连接失败：{exc}\n请确认后端已启动、URL 正确（默认 {args.url}）")


if __name__ == "__main__":
    main()
