import type { ApplicationProfile, VersionProfilePlan } from '../api/windows-applications-api'

export function versionProfilePlan(
  latestVersionId: number,
  profiles: ApplicationProfile[],
  selected: Record<number, boolean>,
): VersionProfilePlan {
  const items = profiles
    .filter(({ profileId, policy }) => selected[profileId] || policy === 'latest')
    .map(({ profileId, policy }) => ({
      profileId,
      previous: policy,
      policy: selected[profileId] ? 'new' : 'keep',
    }))
  return { latestVersionId, items }
}
