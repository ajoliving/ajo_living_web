"""模拟 ESP32 门铃设备（含下视角 UVC）：连后端、发 trigger、发两路视频/音频帧。

用法：python scripts/simulate.py ws://127.0.0.1:8000/xiaozhi/v1/
"""
import asyncio
import json
import sys

import aiohttp
from doorbell import protocol


async def main(url: str):
    async with aiohttp.ClientSession() as session:
        async with session.ws_connect(url, headers={"Device-Id": "mac-sim", "Client-Id": "uuid-sim"}) as ws:
            hello = await ws.receive_json()
            print("server hello:", json.dumps(hello, ensure_ascii=False))
            cfg = await ws.receive_json()
            print("config:", json.dumps(cfg, ensure_ascii=False))
            # 上报状态（开始流，下视角相机在线）
            await ws.send_json({"type": "doorbell", "action": "status", "work_mode": 0,
                                "ring_duration": 30, "streaming": True, "low_cam": True})
            # 触发
            await ws.send_json({"type": "doorbell", "action": "trigger"})
            # 发 20 帧前视 + 20 帧下视角 + 若干音频
            for i in range(20):
                await ws.send_bytes(protocol.build_binary(protocol.VIDEO, b"\xff\xd8front" + bytes([i])))
                await ws.send_bytes(protocol.build_binary(protocol.VIDEO_LOW, b"\xff\xd8low" + bytes([i])))
                await asyncio.sleep(0.2)
            await ws.send_bytes(protocol.build_binary(protocol.AUDIO, b"opus-sim"))
            await asyncio.sleep(1)
            await ws.send_json({"type": "doorbell", "action": "status", "streaming": False})
            print("simulate done")


if __name__ == "__main__":
    asyncio.run(main(sys.argv[1] if len(sys.argv) > 1 else "ws://127.0.0.1:8000/xiaozhi/v1/"))
