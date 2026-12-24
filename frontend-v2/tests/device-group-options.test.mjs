import assert from 'node:assert/strict'
import test from 'node:test'
import { getDeviceGroupOptions } from '../src/features/devices/utils/device-group-options.ts'

test('editing a device retains assigned groups missing from the directory without changing cached options', () => {
  const options = Object.freeze([{ value: '1', label: 'Support' }])
  const assigned = [{ id: 2, name: 'Field' }, { id: 1, name: 'Old name' }]
  assert.deepEqual(getDeviceGroupOptions(options, assigned), [
    { value: '1', label: 'Support' },
    { value: '2', label: 'Field' },
  ])
})

test('assigned groups remain available while the directory loads', () => {
  assert.deepEqual(getDeviceGroupOptions(undefined, [{ id: 4, name: 'IT' }]), [{ value: '4', label: 'IT' }])
  assert.deepEqual(getDeviceGroupOptions(), [])
})
