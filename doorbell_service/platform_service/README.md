# 門鈴服務測試環境

AJO 測試站「管理中心 → 智能門鈴」提供按大廈管理的設備表格、新增、編輯、啟停與工作模式設定。門鈴綁定大廈後，AJO 後端校驗會員當前大廈可見權限，該大廈會員無需個人配對即可在「我的大廈 → 智能門鈴」查看、接聽及掛斷。這是大廈共享設備模型，不應用於需要單位私隱隔離的私人門鈴。

設備網關監聽 `127.0.0.1:20052`，測試設備接入地址為 `wss://test.ajoliving.skylinedances.com/doorbell/xiaozhi/v1/`，以 `Client-Id` 和 `Authorization: Bearer <設備密鑰>` 連接。設備密鑰加密保存，僅管理員可在設備表查看；加密密鑰放在受限的服務環境文件中，應與資料庫分別備份。服務間 API 需憑證且不公開，短期票據綁定設備、大廈及版本；改綁或停用中斷觀看並使舊票據失效。未完成設備大廈權限變更對已建立連線的即時撤銷；現有連線直到關閉或設備改綁才終止。

測試設備 `ajo-test-doorbell` 由 `doorbell-test-device.service` 常駐，綁定時安大廈 `0419900`，每 30 秒模擬按鈴，不模擬語音。無 MQTT。真機 WSS、憑證、畫面及對講尚未驗證。只在開啟畫面期間接收來電，無後台推送、事件歷史、錄像回放、OTA、多實例和完整運維功能。

測試：`PYTHONPATH=vendor:. python3 -m pytest -q platform_service/tests/test_building_access.py`。狀態：`sudo systemctl status doorbell-platform doorbell-test-device`。此為測試環境，不應當作已完成生產驗收的服務。
