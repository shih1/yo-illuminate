const fs = require('fs');
const { ILLUMINATE_DIR, SETTINGS_PATH, DEFAULT_S1_URL, DEFAULT_SLEEP_IDLE_SEC } = require('../s1/config');

const DEFAULT_SETTINGS = {
  alwaysOnTop: false,
  allWorkspaces: false,
  pollIntervalMs: 1000,
  loopThreshold: 3,
  s1Endpoint: DEFAULT_S1_URL,
  s1SleepIdleSec: DEFAULT_SLEEP_IDLE_SEC,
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

function saveSettings(next) {
  try {
    fs.mkdirSync(ILLUMINATE_DIR, { recursive: true });
    fs.writeFileSync(SETTINGS_PATH, JSON.stringify(next, null, 2) + '\n', 'utf8');
  } catch {
    // non-fatal
  }
}

module.exports = {
  DEFAULT_SETTINGS,
  loadSettings,
  saveSettings,
};
