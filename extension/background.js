// PP-Proxy Background Service Worker

// Set default icon
chrome.runtime.onInstalled.addListener(() => {
  chrome.action.setBadgeText({ text: '' });
});

// Periodically poll server status and update badge
chrome.alarms.create('healthcheck', { periodInMinutes: 1 });

chrome.alarms.onAlarm.addListener(async (alarm) => {
  if (alarm.name !== 'healthcheck') return;

  const saved = await chrome.storage.local.get(['server', 'token']);
  const server = saved.server || 'http://127.0.0.1:8080';

  try {
    const res = await fetch(`${server}/api/version`);
    if (res.ok) {
      chrome.action.setBadgeText({ text: '●' });
      chrome.action.setBadgeBackgroundColor({ color: '#059669' });
    } else {
      chrome.action.setBadgeText({ text: '○' });
      chrome.action.setBadgeBackgroundColor({ color: '#64748b' });
    }
  } catch {
    chrome.action.setBadgeText({ text: '○' });
    chrome.action.setBadgeBackgroundColor({ color: '#64748b' });
  }
});

// Listen for keyboard shortcut
chrome.commands?.onCommand?.addListener((cmd) => {
  if (cmd === 'toggle-proxy') {
    chrome.action.openPopup();
  }
});
