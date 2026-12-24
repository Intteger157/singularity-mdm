import assert from 'node:assert/strict'
import test from 'node:test'
import { deriveDashboardMetrics } from '../src/features/dashboard/lib/dashboard-metrics.ts'

const bucket = (stringAttr, number) => ({ stringAttr, intAttr: 0, number })

const summary = {
  devicesTotal: 12,
  devicesEnrolled: 10,
  devicesEnrolledLastMonth: 3,
  statusSummary: [bucket('green', 7), bucket('yellow', 2), bucket('red', 1), bucket('brown', 2)],
  installSummary: [bucket('SUCCESS', 10), bucket('Version mismatch', 4), bucket('FAILURE', 2)],
}

test('overlapping deployment results and enrollment do not increase connectivity totals', () => {
  const metrics = deriveDashboardMetrics(summary)
  assert.deepEqual(metrics.installs, { success: 10, mismatch: 4, failure: 2 })
  assert.equal(metrics.notEnrolled, 2)
  assert.deepEqual(metrics.fleetHealth, [
    { code: 'green', count: 7 },
    { code: 'yellow', count: 2 },
    { code: 'red', count: 1 },
    { code: 'grey', count: 0 },
    { code: 'brown', count: 2 },
  ])
  assert.equal(metrics.fleetHealth.reduce((sum, item) => sum + item.count, 0), metrics.total)
})

test('devices absent from a partial response have unknown connectivity', () => {
  const metrics = deriveDashboardMetrics({ ...summary, statusSummary: [bucket('green', 8), bucket('grey', 1)] })
  assert.equal(metrics.fleetHealth.find(({ code }) => code === 'grey').count, 4)
  assert.equal(metrics.fleetHealth.find(({ code }) => code === 'red').count, 0)
})

test('inconsistent server totals are flagged before rendering percentages', () => {
  assert.equal(deriveDashboardMetrics({ ...summary, devicesTotal: 11 }).inconsistent, true)
  assert.equal(deriveDashboardMetrics({ ...summary, devicesEnrolled: 13 }).inconsistent, true)
})
