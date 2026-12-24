import assert from 'node:assert/strict'
import test from 'node:test'
import { buildNavigation, filterNavigation } from '../src/layouts/navigation.ts'

const globalAdmin = { lockedPlatform: null, allowsPlatform: () => true, isAdministrator: true }

test('section search matches localized words in either order without crossing platforms', () => {
  const label = 'Windows Management Devices'
  const keywords = ['Управление Windows', 'Устройства']
  assert.equal(filterNavigation(label, 'devices windows', keywords), 1)
  assert.equal(filterNavigation(label, 'Устройства   WINDOWS', keywords), 1)
  assert.equal(filterNavigation(label, 'android devices', keywords), 0)
})

test('device details highlight exactly one platform and keep it when opening the dashboard', () => {
  for (const platform of ['windows', 'android']) {
    const nav = buildNavigation('/devices/ID-1', platform, globalAdmin)
    const active = nav.groups.flatMap((group) => group.items.filter((item) => item.active))
    assert.deepEqual(active.map((item) => item.destination), [{ to: '/devices', search: { platform } }])
    assert.equal(nav.dashboard.destination.search.platform, platform)
  }
})

test('management routes determine the dashboard platform and preserve the active parent', () => {
  const nav = buildNavigation('/windows/configurations/17', undefined, globalAdmin)
  assert.equal(nav.dashboard.destination.search.platform, 'windows')
  const active = nav.groups.flatMap((group) => group.items.filter((item) => item.active))
  assert.deepEqual(active.map((item) => item.destination.to), ['/windows/configurations'])
  const android = buildNavigation('/applications/17', 'windows', globalAdmin)
  assert.equal(android.dashboard.destination.search.platform, 'android')
})

test('restricted navigation excludes administration and out-of-scope shortcuts', () => {
  const nav = buildNavigation('/devices', 'android', {
    lockedPlatform: 'windows',
    allowsPlatform: (platform) => platform === 'windows',
    isAdministrator: false,
  })
  assert.deepEqual(nav.groups.map(({ id }) => id), ['windows'])
  assert.equal(nav.groups[0].plugins, undefined)
  assert.equal(nav.groups[0].items[0].active, true)
  assert.equal(nav.dashboard.destination.search.platform, 'windows')
})
