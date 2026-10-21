import { get, post, put, remove, http, key } from '@/shared/api/http'

export interface ContactField { id?: number; label: string; value: string; button_label: string }
export interface SupportContact {
	content_revision?: number
  id: number
  kind: 'qq_group' | 'wechat_group' | 'official_account' | 'other'
  title: string
  summary: string
  description: string
  visible: boolean
  has_image: boolean
  image_version: number
  fields: ContactField[]
}
export type ContactInput = Omit<SupportContact, 'id' | 'has_image' | 'image_version' | 'content_revision'>
export interface SupportUpdates { revision: number; seen_revision: number; unread: boolean }
export const contactImage = (item: SupportContact) => `/api/v1/support/contacts/${item.id}/image?v=${item.image_version}`
export const supportApi = {
  contacts: () => get<{ contacts: SupportContact[] } & SupportUpdates>('/support/contacts'),
  updates: () => get<SupportUpdates>('/support/updates'),
  read: (revision: number) => post<SupportUpdates>('/support/read', { revision }),
  adminContacts: () => get<{ contacts: SupportContact[] }>('/admin/support/contacts'),
  create: (data: ContactInput) => post<{ id: number }>('/admin/support/contacts', data),
  update: (id: number, data: ContactInput) => put('/admin/support/contacts/' + key(id), data),
  uploadImage: (id: number, file: File) => http.put('/admin/support/contacts/' + key(id) + '/image', file, { headers: { 'Content-Type': file.type } }),
  deleteImage: (id: number) => remove('/admin/support/contacts/' + key(id) + '/image'),
  move: (id: number, direction: 'up' | 'down') => post('/admin/support/contacts/' + key(id) + '/move', { direction }),
}
