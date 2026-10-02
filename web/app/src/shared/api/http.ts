import axios, { AxiosError } from 'axios'

export const http = axios.create({ baseURL: '/api/v1', withCredentials: true, timeout: 20000 })
http.interceptors.response.use(
  (r) => r,
  (error: AxiosError<{ error?: string }>) => {
    if (error.response?.status === 401 && !error.config?.url?.startsWith('/auth/')) {
      window.dispatchEvent(new Event('session-expired'))
    }
    return Promise.reject(
      new Error(
        error.response?.data?.error ||
          (error.code === 'ECONNABORTED'
            ? '请求超时，请重试'
            : '暂时无法连接服务，请检查网络后重试'),
      ),
    )
  },
)
export async function get<T>(path: string, params?: object): Promise<T> {
  return (await http.get<T>(path, { params })).data
}
export async function post<T>(path: string, data?: unknown): Promise<T> {
  return (await http.post<T>(path, data)).data
}
export async function put<T>(path: string, data: unknown): Promise<T> {
  return (await http.put<T>(path, data)).data
}
export async function remove(path: string): Promise<void> {
  await http.delete(path)
}
export const key = encodeURIComponent
