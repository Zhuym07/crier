// 服务模式的桥接层：把 Wails 的 window.go.main.App 换成同名的 HTTP 调用，
// 让 frontend/app.js 一行都不用改。桌面版不会加载这个文件。
(function () {
  if (window.go && window.go.main && window.go.App) return;

  // 这两个方法在桌面版是"用系统浏览器打开"，这里改成开新标签页。
  const OPEN_IN_TAB = { OpenReleasesPage: true, OpenPluginReleasePage: true };
  const METHODS = [
    'GetConfig', 'SaveConfig', 'GetLastError', 'ListPrinters', 'TestPrint',
    'TestEmail', 'TestAI', 'PreviewDataURL', 'CheckNow', 'History', 'Acknowledge',
    'ListPlugins', 'SavePlugin', 'SetPluginEnabled', 'RemovePlugin',
    'PickPluginExecutable', 'PluginReleaseURL', 'OpenPluginReleasePage',
    'CheckUpdate', 'CurrentVersion', 'DownloadUpdate', 'InstallUpdate',
    'OpenReleasesPage',
  ];

  async function call(name, args) {
    const response = await fetch('/api/' + name, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(args || []),
      credentials: 'same-origin',
    });
    if (response.status === 401) {
      location.href = '/login';
      throw new Error('需要登录');
    }
    const text = await response.text();
    let payload = null;
    if (text) {
      try {
        payload = JSON.parse(text);
      } catch {
        payload = text;
      }
    }
    if (!response.ok) {
      const message = payload && payload.error ? payload.error : String(payload || response.status);
      throw new Error(message);
    }
    if (OPEN_IN_TAB[name] && typeof payload === 'string' && payload) {
      window.open(payload, '_blank', 'noopener');
      return null;
    }
    return payload;
  }

  const App = {};
  for (const name of METHODS) {
    App[name] = (...args) => call(name, args);
  }
  window.go = { main: { App } };

  // app.js 只用到这里两个 runtime 能力，其余（托盘事件）在浏览器里没有意义。
  window.runtime = window.runtime || {};
  window.runtime.BrowserOpenURL = (url) => window.open(url, '_blank', 'noopener');
  window.runtime.EventsOn = () => () => {};
  window.runtime.EventsOff = () => {};
})();
