import { apiBase } from '@/utils/config'
import axios from 'axios'
import { ElMessage as Message } from 'element-plus'
import pinia from '@/store'
import { useUserStore } from '@/store/modules/user'
import { getToken } from '@/utils/auth'

// create an axios instance
const service = axios.create({
  baseURL: apiBase, // url = base url + request url
  // withCredentials: true, // send cookies when cross-domain requests
  timeout: 30000 // Allow ledger queries to complete during node startup.
})

// request interceptor
service.interceptors.request.use(
  config => {
    // do something before request is sent

    if (useUserStore(pinia).token) {
      // let each request carry token
      // ['X-Token'] is a custom headers key
      // please modify it according to the actual situation
      config.headers['Authorization'] = getToken()
    }
    return config
  },
  error => {
    // do something with request error
    console.log(error) // for debug
    return Promise.reject(error)
  }
)

// response interceptor
service.interceptors.response.use(
  /**
   * If you want to get http information such as headers or status
   * Please return  response => response
  */

  /**
   * Determine the request status by custom code
   * Here is just an example
   * You can also judge the status by HTTP Status Code
   */
  response => {
    const res = response.data
    // console.log(res)
    // if the custom code is not 200, it is judged as an error.
    if (res.code !== 200) {
      Message({
        message: res.message || 'Error',
        type: 'error',
        duration: 5 * 1000
      })
      return Promise.reject(new Error(res.message || 'Error'))
    } else {
      return res
    }
  },
  error => {
    console.log('err' + error) // for debug
    Message({
      message: error.response?.data?.message || error.message,
      type: 'error',
      duration: 5 * 1000
    })
    return Promise.reject(error)
  }
)

export default service
