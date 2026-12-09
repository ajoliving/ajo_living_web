"""ffmpeg MP4 录制：OPUS 经 opuslib 解码为 PCM，与 JPEG 帧流经两条 FIFO 喂给单条 ffmpeg。"""
import asyncio
import os
import queue
import shutil
import subprocess
import threading
import time

import opuslib

SAMPLE_RATE = 16000
FRAME_DURATION = 60  # ms
FRAME_SAMPLES = SAMPLE_RATE * FRAME_DURATION // 1000  # 960
VIDEO_FPS = 5


class OpusDecoder:
    def __init__(self):
        self.decoder = opuslib.Decoder(SAMPLE_RATE, 1)

    def decode(self, frame: bytes) -> bytes:
        return self.decoder.decode(frame, FRAME_SAMPLES)


class Recorder:
    def __init__(self, recordings_dir: str):
        self.recordings_dir = recordings_dir
        self.session = None  # dict 或 None

    def start(self, uuid: str):
        if self.session is not None:
            return
        stamp = time.strftime("%Y%m%d-%H%M%S")
        session_dir = os.path.join(self.recordings_dir, uuid, stamp)
        os.makedirs(session_dir, exist_ok=True)
        video_fifo = os.path.join(session_dir, "video.fifo")
        audio_fifo = os.path.join(session_dir, "audio.fifo")
        if not self._make_fifo(video_fifo) or not self._make_fifo(audio_fifo):
            self._cleanup_fifos(video_fifo, audio_fifo)
            return
        out = os.path.join(session_dir, "recording.mp4")
        ffmpeg_bin = shutil.which("ffmpeg")
        if ffmpeg_bin is None:
            try:
                import imageio_ffmpeg
                ffmpeg_bin = imageio_ffmpeg.get_ffmpeg_exe()
            except Exception:
                ffmpeg_bin = None
        cmd = [
            ffmpeg_bin or "ffmpeg", "-y", "-loglevel", "error",
            "-framerate", str(VIDEO_FPS), "-f", "image2pipe", "-i", video_fifo,
            "-f", "s16le", "-ar", str(SAMPLE_RATE), "-ac", "1", "-i", audio_fifo,
            "-c:v", "libx264", "-preset", "veryfast", "-pix_fmt", "yuv420p",
            "-c:a", "aac", "-b:a", "64k",
            "-shortest", out,
        ]
        try:
            proc = subprocess.Popen(cmd, stdin=subprocess.DEVNULL)
        except OSError as exc:
            self._cleanup_fifos(video_fifo, audio_fifo)
            print(f"[recorder] ffmpeg failed to start: {exc}")
            return
        time.sleep(0.2)
        if proc.poll() is not None:
            self._cleanup_fifos(video_fifo, audio_fifo)
            print(f"[recorder] ffmpeg exited early: {proc.returncode}")
            return
        self.session = {
            "uuid": uuid,
            "dir": session_dir,
            "out": out,
            "proc": proc,
            "video_fifo": video_fifo,
            "audio_fifo": audio_fifo,
            "video_q": queue.Queue(maxsize=64),
            "audio_q": queue.Queue(maxsize=256),
            "active": True,
            "decoder": OpusDecoder(),
        }
        self._start_writer("video")
        self._start_writer("audio")

    @staticmethod
    def _make_fifo(path: str) -> bool:
        """Create a named pipe, removing any stale leftover first."""
        try:
            os.unlink(path)
        except FileNotFoundError:
            pass
        try:
            os.mkfifo(path)
            return True
        except OSError as exc:
            print(f"[recorder] failed to create fifo {path}: {exc}")
            return False

    @staticmethod
    def _cleanup_fifos(*paths: str) -> None:
        for p in paths:
            try:
                os.unlink(p)
            except OSError:
                pass

    def _start_writer(self, kind: str):
        session = self.session
        fifo = session["video_fifo"] if kind == "video" else session["audio_fifo"]
        q = session["video_q"] if kind == "video" else session["audio_q"]

        def writer():
            try:
                fd = os.open(fifo, os.O_WRONLY)
            except OSError:
                return
            with os.fdopen(fd, "wb") as f:
                while True:
                    try:
                        chunk = q.get(timeout=0.5)
                    except queue.Empty:
                        if not session["active"] and q.empty():
                            break
                        continue
                    if chunk is None:
                        break
                    try:
                        f.write(chunk)
                    except (BrokenPipeError, OSError):
                        break

        t = threading.Thread(target=writer, daemon=True)
        t.start()
        session[kind + "_writer"] = t

    def add_video(self, jpeg: bytes):
        if self.session:
            try:
                self.session["video_q"].put_nowait(jpeg)
            except queue.Full:
                pass

    def add_audio(self, opus: bytes):
        if self.session:
            try:
                pcm = self.session["decoder"].decode(opus)
                self.session["audio_q"].put_nowait(pcm)
            except Exception:
                pass  # 解码失败丢弃，不中断录制

    async def stop(self):
        """Stop the active session, off the event loop.

        Blocking work (joining writer threads, waiting on ffmpeg, unlinking
        FIFOs) runs in a worker thread so the event loop is never blocked.
        """
        session = self.session
        if session is None:
            return
        session["active"] = False
        session["video_q"].put(None)
        session["audio_q"].put(None)
        await asyncio.to_thread(self._finalize, session)
        self.session = None

    def _finalize(self, session: dict):
        """Wait for writers to drain, ffmpeg to exit, then unlink FIFOs."""
        # Writers exit on the None sentinel (within ~0.5s); joining them closes
        # the FIFO write ends so ffmpeg sees EOF and finalizes the mux.
        for name in ("video_writer", "audio_writer"):
            t = session.get(name)
            if t is not None and t.is_alive():
                t.join(timeout=10)
        try:
            session["proc"].wait(timeout=10)
        except subprocess.TimeoutExpired:
            session["proc"].kill()
        self._cleanup_fifos(session["video_fifo"], session["audio_fifo"])
