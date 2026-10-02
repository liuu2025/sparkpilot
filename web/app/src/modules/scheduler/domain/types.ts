import type { components } from '@/shared/api/schema'
export type Job = components['schemas']['ExecutionJob']
export interface JobPage {
  jobs: Job[]
  total: number
}
