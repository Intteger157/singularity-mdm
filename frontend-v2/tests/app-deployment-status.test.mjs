import assert from 'node:assert/strict'
import test from 'node:test'
import { deploymentSummary } from '../src/features/windows/applications/utils/app-deployment-status.ts'

test('inventory remains visible after a late cancellation or a skipped deployment', () => {
  for (const inventoryStatus of ['current', 'newer', 'older', 'present']) {
    for (const status of ['Success', 'Skipped', 'Canceled']) {
      assert.deepEqual(deploymentSummary({ status, inventoryStatus }), { installed: true, showAttempt: false })
    }
  }
})

test('inventory never hides failures or active updates, or assumes an unmatched install', () => {
  for (const status of ['Pending', 'Downloading', 'Installing', 'Failed', 'Timeout']) {
    assert.deepEqual(deploymentSummary({ status, inventoryStatus: 'older' }), { installed: true, showAttempt: true })
  }
  assert.deepEqual(deploymentSummary({ status: 'Canceled' }), { installed: false, showAttempt: true })
})
