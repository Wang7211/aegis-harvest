<template>
  <main class="auth-page">
    <section class="auth-story">
      <RouterLink to="/batch" class="auth-brand">
        <span><FlowIcon name="Sprout" /></span>
        AegisHarvest
        <small>SECURE SUPPLY CHAIN</small>
      </RouterLink>
      <div class="auth-message">
        <span class="auth-kicker">农产品可信供应链协作平台</span>
        <h1>
          让每一次流转，
          <br />
          都有可信依据。
        </h1>
        <p>
          连接原料、检验、加工、运输与销售，
          <br class="desktop-only" />
          让来源可查、流向可追、责任可溯。
        </p>
        <div class="auth-journey">
          <div v-for="s in stages" :key="s.id">
            <FlowIcon :name="s.icon" />
            <span>{{ s.name }}</span>
          </div>
        </div>
        <div class="auth-assurance">
          <FlowIcon name="ShieldCheck" />
          <div>
            <strong>协作有序，资料可控</strong>
            <small>企业身份核验 · 业务签名确认 · 资料加密共享</small>
          </div>
        </div>
      </div>
      <footer>AegisHarvest · 从产地到销售，连接每一份信任</footer>
    </section>
    <section class="auth-form-side">
      <div class="auth-form-wrap">
        <span class="eyebrow">{{ registerMode ? 'JOIN THE WORKSPACE' : 'WELCOME BACK' }}</span>
        <h2>{{ registerMode ? '创建协作账号' : '登录协作空间' }}</h2>
        <p class="auth-description">
          {{
            registerMode
              ? '创建个人账号后，申请企业入驻或加入已有企业。'
              : '使用你的账号，继续办理供应链业务。'
          }}
        </p>
        <el-form
          ref="formRef"
          :model="form"
          :rules="rules"
          label-position="top"
          @submit.prevent="submit"
        >
          <el-form-item label="账号" prop="username">
            <el-input
              v-model="form.username"
              placeholder="请输入用户名"
              autocomplete="username"
              size="large"
              maxlength="100"
            />
          </el-form-item>
          <el-form-item label="密码" prop="password">
            <el-input
              v-model="form.password"
              type="password"
              placeholder="请输入密码"
              :autocomplete="registerMode ? 'new-password' : 'current-password'"
              show-password
              size="large"
            />
          </el-form-item>
          <el-form-item v-if="registerMode" label="确认密码" prop="password2">
            <el-input
              v-model="form.password2"
              type="password"
              placeholder="请再次输入密码"
              autocomplete="new-password"
              show-password
              size="large"
            />
          </el-form-item>
          <p v-if="registerMode" class="auth-help">
            密码至少 8 位。业务权限在企业和成员审核后开通。
          </p>
          <el-button class="auth-submit" native-type="submit" type="primary" :loading="loading">
            {{ registerMode ? '注册' : '登录' }}
          </el-button>
        </el-form>
        <div class="auth-switch">
          {{ registerMode ? '已有账号？' : '还没有账号？' }}
          <RouterLink
            :to="{
              path: registerMode ? '/login' : '/register',
              query: { redirect: route.query.redirect }
            }"
          >
            {{ registerMode ? '立即登录' : '立即注册' }}
          </RouterLink>
        </div>
        <RouterLink to="/batch" class="auth-public">
          <FlowIcon name="Search" />
          无需登录，查询农产品溯源
        </RouterLink>
        <RouterLink to="/blockchain-explorer" class="auth-public"><FlowIcon name="Layers" />无需登录，查询区块链记录</RouterLink>
        <p class="auth-privacy">
          <FlowIcon name="Key" />
          业务资料在本机加密，敏感内容按授权访问。
        </p>
      </div>
    </section>
  </main>
</template>
<script setup>
import { computed, reactive, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import { useUserStore } from '@/store/modules/user'
import { stages, errorMessage } from '@/utils/business'
import FlowIcon from './FlowIcon.vue'
const props = defineProps({ mode: { type: String, default: 'login' } }),
  registerMode = computed(() => props.mode === 'register'),
  router = useRouter(),
  route = useRoute(),
  user = useUserStore(),
  formRef = ref(),
  loading = ref(false),
  form = reactive({ username: '', password: '', password2: '' })
const rules = {
  username: [{ required: true, message: '请输入用户名', trigger: 'blur' }],
  password: [
    { required: true, message: '请输入密码', trigger: 'blur' },
    {
      validator: (_, value, cb) =>
        cb(registerMode.value && value.length < 8 ? new Error('请输入至少 8 位密码') : undefined),
      trigger: 'blur'
    }
  ],
  password2: [
    {
      validator: (_, value, cb) =>
        cb(value !== form.password || !value ? new Error('两次输入的密码需保持一致') : undefined),
      trigger: 'blur'
    }
  ]
}
async function submit() {
  if (loading.value) return
  try {
    await formRef.value.validate()
  } catch {
    return
  }
  loading.value = true
  try {
    if (registerMode.value) {
      await user.register({ ...form, userType: '消费者' })
      ElMessage.success('注册成功，请登录后办理企业入驻或成员申请')
      await router.replace({ path: '/login', query: { redirect: route.query.redirect } })
    } else {
      await user.login(form)
      const target =
        typeof route.query.redirect === 'string' &&
        /^\/(workspace|batch|trace)(\/|$)/.test(route.query.redirect)
          ? route.query.redirect
          : '/workspace/overview'
      await router.replace(target)
    }
  } catch (e) {
    ElMessage.error(errorMessage(e))
  } finally {
    loading.value = false
  }
}
</script>
<style scoped>
.auth-page {
  display: grid;
  grid-template-columns: 1.05fr 1fr;
  min-height: 100vh;
  background: white;
}
.auth-story {
  background: #123d31;
  color: white;
  padding: 42px 56px;
  display: flex;
  flex-direction: column;
  position: relative;
  overflow: hidden;
}
.auth-story:after {
  content: '';
  position: absolute;
  width: 620px;
  height: 620px;
  border: 1px solid #a9c9b20c;
  border-radius: 50%;
  bottom: -230px;
  left: -130px;
  box-shadow:
    0 0 0 80px #b5d7bd04,
    0 0 0 160px #b5d7bd03;
  pointer-events: none;
}
.auth-brand {
  display: flex;
  align-items: center;
  gap: 12px;
  font-size: 25px;
  letter-spacing: 2px;
  font-weight: 650;
  z-index: 1;
}
.auth-brand > span {
  width: 36px;
  height: 40px;
  background: #b6d7ab;
  border-radius: 10px;
  color: #1c4a30;
  display: grid;
  place-items: center;
}
.auth-brand svg {
  width: 24px;
  height: 24px;
}
.auth-brand small {
  font-size: 10px;
  letter-spacing: 2px;
  color: #9bbb9f;
  margin-left: 2px;
}
.auth-message {
  margin: auto 0;
  max-width: 580px;
  padding: 70px 0;
  position: relative;
  z-index: 1;
}
.auth-kicker {
  font-size: 13px;
  color: #a6c5ad;
  letter-spacing: 1px;
}
.auth-message h1 {
  font-size: 44px;
  letter-spacing: 0;
  line-height: 1.5;
  font-weight: 550;
  margin: 24px 0;
}
.auth-message > p {
  font-size: 15px;
  line-height: 2;
  color: #9abbab;
}
.auth-journey {
  display: flex;
  margin: 46px 0 40px;
  border-top: 1px solid #ffffff16;
  padding-top: 28px;
  gap: 0;
}
.auth-journey > div {
  display: flex;
  align-items: flex-start;
  flex-direction: column;
  gap: 12px;
  flex: 1;
  position: relative;
}
.auth-journey > div:not(:last-child):after {
  content: '';
  position: absolute;
  top: 11px;
  left: 40px;
  right: 15px;
  border-top: 1px dashed #7ba88a6b;
}
.auth-journey svg {
  width: 23px;
  height: 23px;
  color: #afd1b4;
}
.auth-journey span {
  font-size: 12px;
  color: #aac4b1;
}
.auth-assurance {
  display: flex;
  gap: 13px;
  align-items: center;
  color: #b7d0bc;
  background: #ffffff05;
  border: 1px solid #ffffff12;
  border-radius: 10px;
  padding: 17px 20px;
  max-width: 410px;
}
.auth-assurance svg {
  width: 23px;
  height: 23px;
}
.auth-assurance strong {
  font-size: 13px;
  font-weight: 500;
}
.auth-assurance small {
  display: block;
  font-size: 11px;
  color: #87a891;
  margin-top: 6px;
}
.auth-story footer {
  font-size: 11px;
  color: #7d9f8b;
  z-index: 1;
}
.auth-form-side {
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 50px 45px;
}
.auth-form-wrap {
  width: 100%;
  max-width: 370px;
}
.auth-form-wrap h2 {
  font-size: 29px;
  letter-spacing: -0.7px;
  margin: 13px 0 12px;
  color: #214435;
}
.auth-description {
  font-size: 14px;
  color: #8b9b91;
  line-height: 1.8;
  margin-bottom: 34px;
}
.auth-form-wrap :deep(.el-form-item) {
  margin-bottom: 23px;
}
.auth-form-wrap :deep(.el-input__wrapper) {
  min-height: 46px;
}
.auth-submit {
  width: 100%;
  height: 46px;
  margin: 5px 0 22px;
  font-size: 15px;
  letter-spacing: 2px;
}
.auth-switch {
  display: flex;
  justify-content: center;
  font-size: 13px;
  color: #8b9d8e;
  gap: 8px;
}
.auth-switch a {
  color: #176b50;
  font-weight: 600;
}
.auth-public {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 7px;
  border-top: 1px solid #e9eee9;
  margin-top: 30px;
  padding-top: 22px;
  color: #6b8976;
  font-size: 13px;
}
.auth-public svg {
  width: 16px;
  height: 16px;
}
.auth-help {
  font-size: 12px;
  line-height: 1.7;
  color: #8c9d91;
  margin-bottom: 18px;
}
.auth-privacy {
  font-size: 11px;
  color: #a2afa6;
  line-height: 1.8;
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 5px;
  margin-top: 30px;
}
.auth-privacy svg {
  width: 13px;
  height: 13px;
}
@media (min-width: 1550px) {
  .auth-story {
    padding: 48px 80px;
  }
  .auth-message h1 {
    font-size: 50px;
  }
  .auth-form-wrap {
    max-width: 390px;
  }
}
@media (max-width: 1000px) {
  .auth-story {
    padding: 35px;
  }
  .auth-message h1 {
    font-size: 34px;
  }
  .auth-form-side {
    padding: 40px 30px;
  }
  .auth-brand small {
    display: none;
  }
  .auth-journey {
    gap: 8px;
  }
  .auth-journey span {
    font-size: 11px;
  }
}
@media (max-width: 760px) {
  .auth-page {
    display: flex;
    flex-direction: column;
  }
  .auth-story {
    padding: 25px 24px;
  }
  .auth-brand {
    font-size: 23px;
  }
  .auth-message {
    padding: 24px 0 0;
  }
  .auth-kicker,
  .auth-message > p,
  .auth-assurance,
  .auth-story footer,
  .auth-journey {
    display: none;
  }
  .auth-message h1 {
    font-size: 25px;
    margin: 0;
    line-height: 1.5;
  }
  .auth-message h1 br {
    display: none;
  }
  .auth-form-side {
    padding: 34px 24px 40px;
    align-items: flex-start;
    flex: 1;
  }
  .auth-form-wrap h2 {
    font-size: 25px;
    margin-top: 8px;
  }
  .auth-description {
    margin-bottom: 25px;
  }
  .auth-form-wrap {
    max-width: 420px;
  }
}
</style>
