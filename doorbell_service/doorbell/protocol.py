"""门铃二进制协议编解码。

设备侧（ESP32 ↔ 后端）复用现有小智二进制 v2 帧头：
    [version(2) | type(2) | reserved(4) | timestamp(4) | payload_size(4) | payload]
type: 0 = OPUS 音频，2 = 前视角 JPEG 视频，3 = 下视角 JPEG 视频。

显示屏侧（后端 ↔ 浏览器）用轻量帧：
    [tag(1) | payload]，tag: 0 = OPUS，1 = 前视角 JPEG，2 = 下视角 JPEG。
"""
import struct

AUDIO = 0
VIDEO = 2
# 下视角（门铃 USB UVC 相机）JPEG 帧。type 1 未占用，但 3 更贴近"视频的第二路"
VIDEO_LOW = 3

TAG_AUDIO = 0
TAG_VIDEO = 1
TAG_VIDEO_LOW = 2

# version(H) type(H) reserved(I) timestamp(I) payload_size(I)
V2_HEADER = struct.Struct(">HHIII")


def build_binary(msg_type: int, payload: bytes, timestamp: int = 0) -> bytes:
    return V2_HEADER.pack(2, msg_type, 0, timestamp, len(payload)) + payload


def parse_binary(data: bytes) -> tuple[int, int, bytes]:
    """解析 v2 帧，返回 (type, timestamp, payload)。非法输入抛 ValueError。"""
    if len(data) < V2_HEADER.size:
        raise ValueError("binary message too short")
    version, msg_type, _reserved, timestamp, payload_size = V2_HEADER.unpack_from(data)
    if version != 2:
        raise ValueError(f"unsupported protocol version: {version}")
    if len(data) != V2_HEADER.size + payload_size:
        raise ValueError(
            f"payload_size mismatch: header declares {payload_size} bytes, "
            f"frame carries {len(data) - V2_HEADER.size}"
        )
    payload = data[V2_HEADER.size:V2_HEADER.size + payload_size]
    return msg_type, timestamp, payload


def build_display_frame(tag: int, payload: bytes) -> bytes:
    return bytes([tag]) + payload


def parse_display_frame(data: bytes) -> tuple[int, bytes]:
    if len(data) < 1:
        raise ValueError("display frame too short")
    return data[0], data[1:]
