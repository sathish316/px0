import test from 'node:test';
import assert from 'node:assert/strict';
import {
  CODEGROK_MASTER_KEY,
  CODEGROK_KEYS,
  CODEGROK_FEATURE_KEYS,
  CODEGROK_SCHEMA,
  isCodeGrokSettingKey,
  isCodeGrokSettingTrue,
  isCodeGrokFeatureEnabled,
  countEnabledCodeGrokFeatures,
} from './codegrok-features.js';

test('all CodeGrok features default to enabled when settings are empty or null', () => {
  for (const key of [CODEGROK_MASTER_KEY, ...CODEGROK_FEATURE_KEYS]) {
    assert.equal(isCodeGrokFeatureEnabled(null, key), true, `${key} should default true for null settings`);
    assert.equal(isCodeGrokFeatureEnabled({}, key), true, `${key} should default true for empty settings`);
  }
  assert.deepEqual(countEnabledCodeGrokFeatures({}), {
    masterOn: true,
    individualOn: CODEGROK_FEATURE_KEYS.length,
    enabled: CODEGROK_FEATURE_KEYS.length,
    total: CODEGROK_FEATURE_KEYS.length,
  });
});

test('disabling an individual feature disables only that feature', () => {
  const settings = { [CODEGROK_KEYS.prgrok]: false, [CODEGROK_KEYS.smells]: 'false' };
  assert.equal(isCodeGrokFeatureEnabled(settings, CODEGROK_KEYS.prgrok), false);
  assert.equal(isCodeGrokFeatureEnabled(settings, CODEGROK_KEYS.smells), false);
  assert.equal(isCodeGrokFeatureEnabled(settings, CODEGROK_KEYS.inline), true);
  assert.equal(isCodeGrokFeatureEnabled(settings, CODEGROK_KEYS.commitgrok), true);
  assert.equal(isCodeGrokFeatureEnabled(settings, CODEGROK_KEYS.visualizations), true);
  const counts = countEnabledCodeGrokFeatures(settings);
  assert.equal(counts.masterOn, true);
  assert.equal(counts.enabled, CODEGROK_FEATURE_KEYS.length - 2);
});

test('master switch off pauses every feature without erasing individual toggles', () => {
  const settings = {
    [CODEGROK_MASTER_KEY]: false,
    [CODEGROK_KEYS.inline]: true,
    [CODEGROK_KEYS.prgrok]: false,
  };
  for (const key of CODEGROK_FEATURE_KEYS) {
    assert.equal(isCodeGrokFeatureEnabled(settings, key), false, `${key} should be disabled when master is off`);
  }
  assert.equal(isCodeGrokSettingTrue(settings, CODEGROK_KEYS.inline), true);
  assert.equal(isCodeGrokSettingTrue(settings, CODEGROK_KEYS.prgrok), false);
  const counts = countEnabledCodeGrokFeatures(settings);
  assert.equal(counts.masterOn, false);
  assert.equal(counts.enabled, 0);
  assert.equal(counts.individualOn, CODEGROK_FEATURE_KEYS.length - 1);
});

test('schema keys and helper set match all feature keys', () => {
  assert.equal(CODEGROK_SCHEMA.length, CODEGROK_FEATURE_KEYS.length + 1);
  for (const item of CODEGROK_SCHEMA) {
    assert.equal(isCodeGrokSettingKey(item.key), true);
    assert.equal(item.type, 'boolean');
    assert.equal(item.default, true);
  }
  assert.equal(isCodeGrokSettingKey('editor.fontSize'), false);
});
