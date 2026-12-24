import assert from 'node:assert/strict'
import test from 'node:test'
import { versionProfilePlan } from '../src/features/windows/applications/utils/version-profile-plan.ts'

const profiles = [
  { profileId: 1, name: 'General', isActive: true, policy: 'latest' },
  { profileId: 2, name: 'Pinned', isActive: true, policy: '30' },
  { profileId: 3, name: 'Test', isActive: false, policy: 'none' },
]
const keep = { profileId: 1, previous: 'latest', policy: 'keep' }

test('no selection keeps Latest on the previous release, even after deselecting it', () => {
  for (const choices of [{}, { 1: false }]) {
    assert.deepEqual(versionProfilePlan(42, profiles, choices), { latestVersionId: 42, items: [keep] })
  }
})

test('choosing only Test never publishes to General or changes an existing pin', () => {
  assert.deepEqual(versionProfilePlan(42, profiles, { 3: true }).items, [
    keep,
    { profileId: 3, previous: 'none', policy: 'new' },
  ])
})

test('only checked profiles get the new release, including a previous pin', () => {
  assert.deepEqual(versionProfilePlan(42, profiles, { 1: true, 2: true }).items, [
    { profileId: 1, previous: 'latest', policy: 'new' },
    { profileId: 2, previous: '30', policy: 'new' },
  ])
})
