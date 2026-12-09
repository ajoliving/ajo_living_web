/* 门铃家庭显示屏前端逻辑 */
const SAMPLE_RATE = 16000;
const FRAME_SIZE = 960;          // 60ms @16k
const OPUS_APPLICATION = 2049;   // OPUS_APPLICATION_AUDIO

// ---- DOM ----
const $ = (id) => document.getElementById(id);
const clockEl = $('clock'), backendDot = $('backend-dot'), deviceDot = $('device-dot');
const videoImg = $('video-img'), videoArea = $('video-area'), videoLow = $('video-low'),
      fallbackEl = $('fallback'), bgImg = $('bg-img'), clockOverlay = $('clock-overlay');
const answerBtn = $('answer-btn'), micBtn = $('mic-btn');
const settingsOverlay = $('settings-overlay'), settingsBtn = $('settings-btn');
const recordingsListEl = $('recordings-list');

// ---- 状态 ----
let ws = null;
let connected = false;            // 后端连接
let deviceConnected = false;      // 门铃连接
let deviceStreaming = false;
let workMode = 0;
let ringDuration = 30;
let answered = false;             // 接听状态
let micOn = false;
let lastVideoTime = 0;
let lowCamPresent = false;        // 下视角 UVC 相机是否在线（由 device.low_cam 决定）
let lastLowTime = 0;

// ---- 音频 ----
let audioCtx = null;
let opusEncoder = null, opusDecoder = null;
let playbackQueue = [];           // Int16Array 队列
let playing = false;
let nextPlayTime = 0;
let activeSources = [];           // 已调度的 AudioBufferSourceNode，供挂断时立即停止
let micStream = null;
let micProcessor = null;
let micGainNode = null;
let pcmAccum = new Int16Array(0);

const knockAudio = new Audio();

// ---- 自动播放解锁 ----
// 浏览器自动播放策略：AudioContext 初始为 suspended，需在首次用户手势时 resume，
// 否则 trigger 敲门声静音、ScriptProcessor.onaudioprocess 不触发（无上行音频）。
// 首次成功 resume 后移除监听器（一次性解锁）。
function unlockAudio() {
  if (audioCtx && audioCtx.state === 'suspended') {
    audioCtx.resume().catch(() => {});
    document.removeEventListener('pointerdown', unlockAudio);
  }
}
window.addEventListener('pointerdown', unlockAudio);

// ---- Safari < 14.1 缺少 AudioBuffer.copyToChannel，补一个等价实现 ----
// 缺失时 createBuffer 后 copyToChannel 会抛 TypeError，导致播放调度异常。
if (typeof AudioBuffer !== 'undefined' && !AudioBuffer.prototype.copyToChannel) {
  AudioBuffer.prototype.copyToChannel = function (source, channelNumber, startInChannel) {
    this.getChannelData(channelNumber).set(source, startInChannel || 0);
  };
}

// ---- 提示音（敲门声）停止引用：触发时重复播放，直到接听/挂断 ----
let knockStop = null;    // 当前提示音的停止函数

// ---- Opus 包装（参考母本 libopus.js 用法） ----
// 注：libopus.js 在浏览器中以 `var Module = function(...){...}; Module.instance = Module();`
// 形式暴露，`window.Module` 是工厂函数（无 _opus_* 方法），真正的实例在
// `window.Module.instance`。因此这里取 `window.ModuleInstance || window.Module.instance`。
function makeOpusEncoder() {
  const mod = window.ModuleInstance || window.Module.instance;
  const size = mod._opus_encoder_get_size(1);
  const ptr = mod._malloc(size);
  if (mod._opus_encoder_init(ptr, SAMPLE_RATE, 1, OPUS_APPLICATION) < 0) throw new Error('encoder init fail');
  const outBuf = mod._malloc(4000);
  return {
    encode(pcm /*Int16Array, FRAME_SIZE*/) {
      const pcmPtr = mod._malloc(pcm.length * 2);
      mod.HEAP16.set(pcm, pcmPtr >> 1);
      const n = mod._opus_encode(ptr, pcmPtr, pcm.length, outBuf, 4000);
      mod._free(pcmPtr);
      if (n < 0) throw new Error('encode fail');
      const out = new Uint8Array(n);
      out.set(new Uint8Array(mod.HEAPU8.buffer, outBuf, n));
      return out;
    },
  };
}
function makeOpusDecoder() {
  const mod = window.ModuleInstance || window.Module.instance;
  const size = mod._opus_decoder_get_size(1);
  const ptr = mod._malloc(size);
  if (mod._opus_decoder_init(ptr, SAMPLE_RATE, 1) < 0) throw new Error('decoder init fail');
  const pcmBuf = mod._malloc(FRAME_SIZE * 2);
  return {
    decode(opus /*Uint8Array*/) {
      const opusPtr = mod._malloc(opus.length);
      mod.HEAPU8.set(opus, opusPtr);
      const n = mod._opus_decode(ptr, opusPtr, opus.length, pcmBuf, FRAME_SIZE, 0);
      mod._free(opusPtr);
      if (n < 0) return null;
      const out = new Int16Array(n);
      out.set(new Int16Array(mod.HEAP16.buffer, pcmBuf, n));
      return out;
    },
  };
}

// ---- 播放调度 ----
function schedulePlayback() {
  if (playing || playbackQueue.length === 0) return;
  playing = true;
  if (nextPlayTime < audioCtx.currentTime + 0.05) nextPlayTime = audioCtx.currentTime + 0.05;
  (function pump() {
    if (playbackQueue.length === 0) { playing = false; return; }
    const pcm = playbackQueue.shift();
    let duration;
    try {
      const buf = audioCtx.createBuffer(1, pcm.length, SAMPLE_RATE);
      buf.copyToChannel(new Float32Array(pcm).map(v => v / 32768), 0);
      const src = audioCtx.createBufferSource();
      src.buffer = buf;
      src.connect(audioCtx.destination);
      // 追踪活动源：挂断时 stopDoorbellAudio() 需要立即停掉它们
      src.onended = () => { activeSources = activeSources.filter(s => s !== src); };
      activeSources.push(src);
      src.start(nextPlayTime);
      duration = buf.duration;
    } catch (err) {
      // 单帧异常不能卡死 playing 标志：否则后续所有音频帧都被丢弃，整段静默。
      console.error('播放调度异常，跳过本帧', err);
      playing = false;
      return;
    }
    nextPlayTime += duration;
    // 提前 200ms 预取下一段，避免停顿
    setTimeout(pump, Math.max(0, (duration * 1000) - 200));
  })();
}
function pushPlayback(pcm) {
  if (!pcm || pcm.length === 0) return;  // 0 采样帧会让 createBuffer 抛异常
  playbackQueue.push(pcm);
  while (playbackQueue.length > 60) playbackQueue.shift();  // 丢弃过旧数据
  schedulePlayback();
}

// 立即停止门铃音频播放（挂断时用）：停掉所有已调度源、清空队列
function stopDoorbellAudio() {
  activeSources.forEach(s => { try { s.stop(); } catch (e) { /* 已结束的源忽略 */ } });
  activeSources = [];
  playbackQueue.length = 0;
  playing = false;
  nextPlayTime = 0;
}

// ---- 视频 ----
let lastVideoUrl = null;
let lastLowUrl = null;

/** 下视角（USB UVC）画中画；独立 blob URL 生命周期，避免与前视互相吊销。 */
function showLowVideo(data) {
  const url = URL.createObjectURL(new Blob([data], { type: 'image/jpeg' }));
  const prevUrl = lastLowUrl;
  lastLowUrl = url;
  videoLow.onload = () => { if (prevUrl) URL.revokeObjectURL(prevUrl); };
  videoLow.onerror = () => { if (prevUrl) URL.revokeObjectURL(prevUrl); };
  videoLow.src = url;
  videoLow.hidden = false;
  lastLowTime = Date.now();
}

function showVideo(data) {
  const url = URL.createObjectURL(new Blob([data], { type: 'image/jpeg' }));
  const prevUrl = lastVideoUrl;
  lastVideoUrl = url;
  // 等新帧真正加载完成后再吊销上一帧的 blob URL。若在旧 URL 仍可能被
  // <img> 加载/解码时就吊销，高速帧流（5fps）下会导致图片解码反复中止、
  // 画面空白。onload/onerror 任一触发即可安全释放上一帧。
  videoImg.onload = () => { if (prevUrl) URL.revokeObjectURL(prevUrl); };
  videoImg.onerror = () => { if (prevUrl) URL.revokeObjectURL(prevUrl); };
  videoImg.src = url;
  videoImg.hidden = false;
  fallbackEl.hidden = true;
  lastVideoTime = Date.now();
}

// 立即关闭图像显示，回到背景（挂断时用）
function hideVideo() {
  videoImg.hidden = true;
  videoLow.hidden = true;
  fallbackEl.hidden = false;
  lastVideoTime = 0;   // 让 updateClock 保持回退，直到新视频帧到达
  lastLowTime = 0;
}

/**
 * 主副画面互换：CSS 上 #video-area.low-pip 表示"前视主画面 + 下视角右下角小窗"，
 * low-main 表示"下视角主画面 + 前视小窗"。点击小窗即可切换。
 */
function setLowView(swapped) {
  if (!lowCamPresent) { videoArea.classList.remove('low-pip', 'low-main'); return; }
  videoArea.classList.toggle('low-main', !!swapped);
  videoArea.classList.toggle('low-pip', !swapped);
}

function clearLowView() {
  lowCamPresent = false;
  videoArea.classList.remove('low-pip', 'low-main');
  videoLow.hidden = true;
  lastLowTime = 0;
}

// 点击"小窗"那一路 → 交换主副
videoLow.addEventListener('click', () => {
  if (!lowCamPresent) return;
  if (videoArea.classList.contains('low-pip')) setLowView(true);
});
videoImg.addEventListener('click', () => {
  if (!lowCamPresent) return;
  if (videoArea.classList.contains('low-main')) setLowView(false);
});

// ---- 提示音（敲门声）：触发时重复循环播放，最多响铃时长（或接听/挂断/停流停止） ----
let knockTimer = null;   // 响铃时长上限定时器
function startRinging() {
  // 结束上一次提示音，避免重复叠加
  if (knockStop) knockStop();
  knockAudio.currentTime = 0;
  knockAudio.loop = true;              // 重复播放
  knockAudio.play().catch(() => {});
  knockStop = () => {
    knockAudio.loop = false;
    knockAudio.pause();
    if (knockTimer) { clearTimeout(knockTimer); knockTimer = null; }
    knockStop = null;
  };
  // 最多重复响 ringDuration 秒，超时即使没人接听也自动停止
  knockTimer = setTimeout(stopRinging, ringDuration * 1000);
}

function stopRinging() {
  if (knockStop) knockStop();
}

// ---- 门锁音（WebAudio 合成"叮"） ----
function playDoorUnlock() {
  const ctx = audioCtx || (audioCtx = new (window.AudioContext || window.webkitAudioContext)({ sampleRate: SAMPLE_RATE }));
  const osc = ctx.createOscillator();
  const gain = ctx.createGain();
  osc.frequency.value = 880;
  gain.gain.setValueAtTime(0.25, ctx.currentTime);
  gain.gain.exponentialRampToValueAtTime(0.001, ctx.currentTime + 0.35);
  osc.connect(gain).connect(ctx.destination);
  osc.start();
  osc.stop(ctx.currentTime + 0.35);
}

// Viewer may be hosted under a reverse proxy prefix, such as /doorbell.
const servicePrefix = location.pathname.split('/viewer/')[0];

// ---- WebSocket ----
function connect() {
  const proto = location.protocol === 'https:' ? 'wss:' : 'ws:';
  const deviceId = decodeURIComponent(location.pathname.split("/").pop());
  const ticket = new URLSearchParams(location.search).get("ticket") || "";
  ws = new WebSocket(`${proto}//${location.host}${servicePrefix}/ws/devices/${encodeURIComponent(deviceId)}?ticket=${encodeURIComponent(ticket)}`);
  ws.binaryType = 'arraybuffer';
  ws.onopen = () => { connected = true; updateDots(); };
  ws.onclose = () => { connected = false; deviceConnected = false; updateDots();
    answered = false; stopMic(); stopDoorbellAudio(); answerBtn.textContent = '接听'; answerBtn.classList.remove('hangup');
    $('call-status').textContent = '連線中斷，請返回並重新開啟'; };
  ws.onmessage = (ev) => {
    if (typeof ev.data === 'string') handleText(JSON.parse(ev.data));
    else handleBinary(ev.data);
  };
}
function sendJson(obj) { if (ws && ws.readyState === WebSocket.OPEN) ws.send(JSON.stringify(obj)); }

function handleText(msg) {
  switch (msg.type) {
    case 'hello':
      applyConfig(msg.config);
      if (msg.device) applyDevice(msg.device);
      break;
    case 'device':
      applyDevice(msg);
      break;
    case 'trigger':
      startRinging();   // 触发：重复播放提示音（门铃音频在接听后才会播放）
      break;
    case 'config':
      applyConfig(msg);
      break;
    case 'call_busy':
    case 'device_offline':
      answered = false;
      stopMic(); stopDoorbellAudio();
      answerBtn.textContent = '接听';
      answerBtn.classList.remove('hangup');
      $('call-status').textContent = msg.type === 'call_busy' ? '已被其他用户接听' : '设备离线';
      break;
    case 'call_state':
      $('call-status').textContent = msg.busy && !msg.mine ? '已被其他用户接听' : '';
      break;
    case 'recordings_list':
      renderRecordings(msg);
      break;
  }
}
function applyConfig(cfg) {
  if (!cfg) return;
  if (cfg.work_mode !== undefined) workMode = cfg.work_mode;
  if (cfg.ring_duration !== undefined) ringDuration = cfg.ring_duration;
  $('ring-duration').value = ringDuration;
  document.querySelectorAll('input[name=work-mode]').forEach(r => { r.checked = String(r.value) === String(workMode); });
  if (cfg.assets) {
    if (cfg.assets.background) bgImg.src = servicePrefix + cfg.assets.background;
    if (cfg.assets.knock) knockAudio.src = servicePrefix + cfg.assets.knock;
  }
}
function applyDevice(dev) {
  deviceConnected = !!dev.connected;
  deviceStreaming = !!dev.streaming;
  // 设备停流/掉线（如响铃时长到自动停流）→ 提示音随之停止，避免无限循环
  if (!deviceStreaming || !deviceConnected) stopRinging();

  // 下视角相机在线才显示画中画；掉线/停流时收起，避免留一张过期小窗
  const hasLow = !!dev.low_cam;
  if (hasLow !== lowCamPresent) {
    if (hasLow) {
      lowCamPresent = true;
      setLowView(false);      // 默认前视为主画面
    } else {
      clearLowView();
    }
  }
  if (!deviceConnected || !deviceStreaming) {
    videoLow.hidden = true;
    lastLowTime = 0;
  }
  updateDots();
}

// ---- 帧统计（诊断用，每秒打印一次到达的音频/视频帧数） ----
let frameStats = { v: 0, l: 0, a: 0 };
setInterval(() => {
  if (frameStats.v || frameStats.l || frameStats.a) {
    console.log(`[diag] 近1秒：视频帧=${frameStats.v} 下视角帧=${frameStats.l} 音频帧=${frameStats.a} 播放队列=${playbackQueue.length}`);
    frameStats.v = frameStats.l = frameStats.a = 0;
  }
}, 1000);

function handleBinary(buf) {
  const arr = new Uint8Array(buf);
  const tag = arr[0];
  const payload = arr.subarray(1);
  if (tag === 1) {                      // 前视角 JPEG 视频
    frameStats.v++;
    showVideo(payload);
  } else if (tag === 2) {               // 下视角（USB UVC）JPEG 视频
    frameStats.l++;
    showLowVideo(payload);
  } else if (tag === 0) {               // OPUS 音频
    frameStats.a++;
    // 门铃音频仅在接听（answered）后才播放；触发响铃阶段只显示图像+重复提示音
    if (answered && audioCtx && opusDecoder) pushPlayback(opusDecoder.decode(payload));
  }
}

// ---- 按钮 ----
answerBtn.addEventListener('click', () => {
  if (audioCtx && audioCtx.state === 'suspended') audioCtx.resume();
  answered = !answered;
  sendJson({ type: 'wake', on: answered });
  if (answered) {
    stopRinging();           // 接听：停止重复提示音，开始播放门铃音频（answered 使音频放行）
    playDoorUnlock();
    answerBtn.textContent = '挂断';
    answerBtn.classList.add('hangup');
  } else {
    stopRinging();           // 挂断：停止提示音
    stopMic();
    stopDoorbellAudio();     // 关闭门铃音频
    hideVideo();             // 关闭图像
    answerBtn.textContent = '接听';
    answerBtn.classList.remove('hangup');
  }
});

micBtn.addEventListener('click', () => {
  if (micOn) stopMic(); else startMic();
});
async function startMic() {
  // 用户手势中先 resume：确保 AudioContext 处于 running，ScriptProcessor
  // 的 onaudioprocess 才会触发（suspended 时无上行音频）。
  if (audioCtx && audioCtx.state === 'suspended') audioCtx.resume();
  try {
    micStream = await navigator.mediaDevices.getUserMedia({
      audio: { channelCount: 1, echoCancellation: false, noiseSuppression: false },
    });
    audioCtx = audioCtx || new (window.AudioContext || window.webkitAudioContext)({ sampleRate: SAMPLE_RATE });
    if (audioCtx.state === 'suspended') audioCtx.resume();
    const src = audioCtx.createMediaStreamSource(micStream);
    micProcessor = audioCtx.createScriptProcessor(4096, 1, 1);
    micProcessor.onaudioprocess = (e) => {
      const data = e.inputBuffer.getChannelData(0);
      const buf = new Int16Array(data.length);
      for (let i = 0; i < data.length; i++) buf[i] = Math.max(-1, Math.min(1, data[i])) * 32767;
      // 累积到 960 再编码
      const merged = new Int16Array(pcmAccum.length + buf.length);
      merged.set(pcmAccum); merged.set(buf, pcmAccum.length);
      pcmAccum = merged;
      while (pcmAccum.length >= FRAME_SIZE && opusEncoder) {
        const frame = pcmAccum.subarray(0, FRAME_SIZE);
        const opus = opusEncoder.encode(new Int16Array(frame));
        if (ws && ws.readyState === WebSocket.OPEN) ws.send(opus.buffer);
        pcmAccum = pcmAccum.subarray(FRAME_SIZE);
      }
    };
    src.connect(micProcessor);
    // 麦克风不送到扬声器（避免回声/啸叫）：接到 0 增益 GainNode 保持
    // ScriptProcessor 在活动音频图中，onaudioprocess 仍会触发。
    micGainNode = audioCtx.createGain();
    micGainNode.gain.value = 0;
    micProcessor.connect(micGainNode);
    micGainNode.connect(audioCtx.destination);
    micOn = true;
    micBtn.textContent = '🔇';
    micBtn.classList.add('active');
  } catch (err) { console.error('mic error', err); }
}
function stopMic() {
  if (micProcessor) { micProcessor.disconnect(); micProcessor = null; }
  if (micGainNode) { micGainNode.disconnect(); micGainNode = null; }
  if (micStream) { micStream.getTracks().forEach(t => t.stop()); micStream = null; }
  pcmAccum = new Int16Array(0);
  micOn = false;
  micBtn.textContent = '🎤';
  micBtn.classList.remove('active');
}

// ---- 设置 ----
settingsBtn.addEventListener('click', () => {
  settingsOverlay.hidden = !settingsOverlay.hidden;
  if (!settingsOverlay.hidden) {
    $('ring-duration').value = ringDuration;
    document.querySelectorAll('input[name=work-mode]').forEach(r => { r.checked = String(r.value) === String(workMode); });
  }
});
$('settings-close').addEventListener('click', () => { settingsOverlay.hidden = true; });
$('settings-save').addEventListener('click', async () => {
  // 后端未下发配置（如后端暂不可达）时可能无选中项：回退到当前 workMode。
  const checkedRadio = document.querySelector('input[name=work-mode]:checked');
  const mode = checkedRadio ? parseInt(checkedRadio.value, 10) : workMode;
  const dur = parseInt($('ring-duration').value, 10) || 30;
  // 上传文件（如选择）。单个上传失败不中断配置保存，也不清空对应文件输入框。
  for (const [key, input] of [['bg', $('bg-file')], ['knock', $('knock-file')]]) {
    if (!input.files.length) continue;
    const fd = new FormData();
    fd.append('file', input.files[0]);
    try {
      const up = await fetch(`/api/upload?key=${key}`, { method: 'POST', body: fd });
      if (!up.ok) { console.error(`upload ${key} failed: HTTP ${up.status}`); continue; }
      input.value = '';
    } catch (err) {
      console.error(`upload ${key} error`, err);
    }
  }
  // 保存配置（HTTP 落盘 + 推设备 + 广播）
  const resp = await fetch('/api/config', { method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ work_mode: mode, ring_duration: dur }) });
  if (resp.ok) {
    // POST 返回的只有 work_mode/ring_duration（无 assets），重新 GET 配置
    // 以获得含 assets 的完整配置，让新背景图/提示音立即生效。
    const res = await fetch('/api/config');
    applyConfig(await res.json());
    settingsOverlay.hidden = true;
  }
});

// ---- SD 已录制文件查询 ----
let recordingsTimeout = null;
function formatSize(bytes) {
  if (bytes >= 1024 * 1024) return (bytes / 1024 / 1024).toFixed(1) + ' MB';
  if (bytes >= 1024) return (bytes / 1024).toFixed(0) + ' KB';
  return bytes + ' B';
}
function renderRecordings(msg) {
  if (recordingsTimeout) { clearTimeout(recordingsTimeout); recordingsTimeout = null; }
  if (msg.error) {
    recordingsListEl.innerHTML = `<div class="rec-err">查询失败：${msg.error}</div>`;
    return;
  }
  const files = msg.files || [];
  if (files.length === 0) {
    recordingsListEl.textContent = '暂无录制文件';
    return;
  }
  recordingsListEl.innerHTML = files.map(f =>
    `<div class="rec-item"><span>${f.path}</span><span class="rec-size">${formatSize(f.size)}</span></div>`
  ).join('');
}
$('recordings-refresh').addEventListener('click', () => {
  if (recordingsTimeout) clearTimeout(recordingsTimeout);
  recordingsListEl.textContent = '查询中…';
  sendJson({ type: 'list_recordings' });
  recordingsTimeout = setTimeout(() => {
    recordingsTimeout = null;
    recordingsListEl.innerHTML = '<div class="rec-err">查询超时（5s）</div>';
  }, 5000);
});

// ---- 时钟与信号检测 ----
function updateClock() {
  const now = new Date();
  const s = [now.getHours(), now.getMinutes(), now.getSeconds()]
    .map(v => String(v).padStart(2, '0')).join(':');
  clockEl.textContent = s;
  clockOverlay.textContent = s;
  // 无视频帧超过 1s → 该路画面隐藏（不论 deviceStreaming 状态，流停止后也能回退）
  const t = Date.now();
  const frontFresh = t - lastVideoTime <= 1000;
  const lowFresh = t - lastLowTime <= 1000;
  if (!frontFresh) videoImg.hidden = true;
  if (!lowFresh) videoLow.hidden = true;

  // 背景回退跟随"当前主画面"：主画面无帧才显示背景+时钟
  const mainIsLow = videoArea.classList.contains('low-main');
  const mainFresh = mainIsLow ? lowFresh : frontFresh;
  fallbackEl.hidden = mainFresh;
}
function updateDots() {
  backendDot.className = 'dot ' + (connected ? 'ok' : 'bad');
  deviceDot.className = 'dot ' + (deviceConnected ? 'ok' : 'bad');
}

// ---- 初始化 ----
async function init() {
  const mod = window.ModuleInstance || (window.Module && window.Module.instance);
  if (typeof mod === 'undefined') {
    // libopus.js 尚未就绪，稍后重试
    setTimeout(init, 200);
    return;
  }
  opusEncoder = makeOpusEncoder();
  opusDecoder = makeOpusDecoder();
  audioCtx = new (window.AudioContext || window.webkitAudioContext)({ sampleRate: SAMPLE_RATE });
  knockAudio.src = servicePrefix + '/assets/knock.wav';
  setInterval(updateClock, 1000);
  updateClock();
  connect();
}
init();
