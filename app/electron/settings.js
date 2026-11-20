const fs = require('fs');
const os = require('os');
const path = require('path');

const SETTINGS_PATH = path.join(os.homedir(), '.illuminate', 'hud-settings.json');

const DEFAULT_SETTINGS = {
  alwaysOnTop: false,
  allWorkspaces: false,
  pollIntervalMs: 1000,
  loopThreshold: 3,
  s1Endpoint: process.env.ILLUMINATE_S1_URL || 'http://127.0.0.1:8080/v1/systemone',
  s1SleepIdleSec: 60,
  s1ModelPath: '',
};

function loadSettings() {
  try {
    if (fs.existsSync(SETTINGS_PATH)) {
      const parsed = JSON.parse(fs.readFileSync(SETTINGS_PATH, 'utf8'));
      return { ...DEFAULT_SETTINGS, ...parsed };
    }
  } catch {
    // fallback to defaults
  }
  return { ...DEFAULT_SETTINGS };
}

module.exports = {
  DEFAULT_SETTINGS,
  loadSettings,
};
