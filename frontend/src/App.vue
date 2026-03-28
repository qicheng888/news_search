<script setup>
import { computed, onMounted, ref } from 'vue'

const query = ref('')
const loading = ref(false)
const error = ref('')
const tookMs = ref(0)
const total = ref(0)
const items = ref([])

const searchLabel = computed(() => (query.value.trim() ? `关键词：${query.value.trim()}` : '当前索引概览'))

function buildSearchURL() {
  const params = new URLSearchParams()
  params.set('q', query.value.trim())
  params.set('size', '10')

  const base = import.meta.env.VITE_API_BASE_URL
  if (!base) {
    return `/api/v1/search?${params.toString()}`
  }
  return `${base.replace(/\/$/, '')}/api/v1/search?${params.toString()}`
}

async function performSearch() {
  loading.value = true
  error.value = ''

  try {
    const response = await fetch(buildSearchURL())
    const payload = await response.json()

    if (!response.ok) {
      throw new Error(payload.error || '搜索请求失败')
    }

    tookMs.value = payload.took_ms || 0
    total.value = payload.total || 0
    items.value = payload.items || []
  } catch (err) {
    error.value = err instanceof Error ? err.message : '未知错误'
    items.value = []
    total.value = 0
    tookMs.value = 0
  } finally {
    loading.value = false
  }
}

function formatTime(value) {
  if (!value) {
    return '未知时间'
  }
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) {
    return value
  }
  return new Intl.DateTimeFormat('zh-CN', {
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
  }).format(date)
}

function submit() {
  performSearch()
}

onMounted(() => {
  performSearch()
})
</script>

<template>
  <main class="page-shell">
    <section class="hero">
      <p class="hero-kicker">Small, Fast, Precise</p>
      <h1>新闻搜索引擎</h1>
      <p class="hero-copy">
        抓取新闻页面，抽取主体内容，结合全文相关性、PageRank 和新鲜度排序。
      </p>

      <form class="search-panel" @submit.prevent="submit">
        <input
          v-model="query"
          class="search-input"
          type="search"
          placeholder="输入关键词，例如：关税、AI 芯片、欧洲央行"
        />
        <button class="search-button" type="submit" :disabled="loading">
          {{ loading ? '搜索中...' : '开始搜索' }}
        </button>
      </form>
    </section>

    <section class="results-panel">
      <header class="results-header">
        <div>
          <p class="section-label">{{ searchLabel }}</p>
          <h2>搜索结果</h2>
        </div>
        <div class="search-meta">
          <span>{{ total }} 条结果</span>
          <span>{{ tookMs }} ms</span>
        </div>
      </header>

      <p v-if="error" class="error-box">{{ error }}</p>
      <p v-else-if="loading" class="state-box">正在请求搜索 API...</p>
      <p v-else-if="items.length === 0" class="state-box">没有命中结果，先运行 crawler 和 ranker 再试。</p>

      <article v-for="item in items" :key="item.url" class="result-card">
        <div class="result-meta">
          <span>{{ item.site_name || '未知站点' }}</span>
          <span>{{ formatTime(item.published_at || item.crawled_at) }}</span>
          <span>PageRank {{ Number(item.pagerank || 0).toFixed(5) }}</span>
        </div>
        <a class="result-title" :href="item.url" target="_blank" rel="noreferrer">
          {{ item.title }}
        </a>
        <p class="result-summary">{{ item.summary }}</p>
        <p class="result-url">{{ item.url }}</p>
      </article>
    </section>
  </main>
</template>
