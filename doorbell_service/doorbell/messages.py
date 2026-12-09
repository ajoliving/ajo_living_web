"""门铃 JSON 控制消息构造（集中在此，避免散落字符串）。"""


def server_hello(session_id: str) -> dict:
    return {
        "type": "hello",
        "version": 1,
        "transport": "websocket",
        "audio_params": {"format": "opus", "sample_rate": 16000, "channels": 1, "frame_duration": 60},
        "session_id": session_id,
    }


def doorbell_wake(on: bool) -> dict:
    return {"type": "doorbell", "action": "wake", "on": bool(on)}


def doorbell_config(work_mode: int, ring_duration: int) -> dict:
    return {"type": "doorbell", "action": "config", "work_mode": int(work_mode), "ring_duration": int(ring_duration)}


def doorbell_list_recordings() -> dict:
    return {"type": "doorbell", "action": "list_recordings"}


def display_hello(session_id: str, config: dict, device: dict) -> dict:
    return {"type": "hello", "session_id": session_id, "config": config, "device": device}


def display_device(uuid: str, connected: bool, streaming: bool, low_cam: bool = False) -> dict:
    return {
        "type": "device",
        "uuid": uuid,
        "connected": bool(connected),
        "streaming": bool(streaming),
        # 下视角 USB UVC 相机是否在线：前端据此显示/隐藏画中画与主副切换按钮
        "low_cam": bool(low_cam),
    }


def display_trigger() -> dict:
    return {"type": "trigger"}


def display_config(work_mode: int, ring_duration: int) -> dict:
    return {"type": "config", "work_mode": int(work_mode), "ring_duration": int(ring_duration)}


def display_recordings_list(files, error=None) -> dict:
    msg = {"type": "recordings_list", "files": list(files)}
    if error:
        msg["error"] = str(error)
    return msg
