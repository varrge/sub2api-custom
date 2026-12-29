<template>
  <div class="h-64">
    <Bar v-if="hasData" :data="chartData" :options="chartOptions" :aria-label="t('agent.trend.title')" role="img" />
    <div v-else class="flex h-full items-center justify-center text-sm text-gray-500 dark:text-dark-400">
      {{ t('agent.trend.empty') }}
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { BarElement, CategoryScale, Chart as ChartJS, LinearScale, Tooltip, type TooltipItem } from 'chart.js'
import { Bar } from 'vue-chartjs'
import type { AgentDailyPoint } from '@/api/agent'
import { formatCurrency } from '@/utils/format'

ChartJS.register(CategoryScale, LinearScale, BarElement, Tooltip)

const props = defineProps<{ data: AgentDailyPoint[] }>()
const { t } = useI18n()

const isDark = ref(document.documentElement.classList.contains('dark'))
const themeObserver = new MutationObserver(() => {
  isDark.value = document.documentElement.classList.contains('dark')
})
onMounted(() => themeObserver.observe(document.documentElement, { attributes: true, attributeFilter: ['class'] }))
onBeforeUnmount(() => themeObserver.disconnect())

const hasData = computed(() => props.data.some((day) => day.revenue > 0))

const chartData = computed(() => ({
  labels: props.data.map((day) => day.date.slice(5)),
  datasets: [
    {
      data: props.data.map((day) => day.profit),
      backgroundColor: '#0d9488',
      hoverBackgroundColor: isDark.value ? '#2dd4bf' : '#0f766e',
      borderRadius: 4,
      maxBarThickness: 24,
    },
  ],
}))

const chartOptions = computed(() => {
  const text = isDark.value ? '#94a3b8' : '#64748b'
  const grid = isDark.value ? '#334155' : '#e2e8f0'
  return {
    responsive: true,
    maintainAspectRatio: false,
    interaction: { mode: 'index' as const, intersect: false },
    scales: {
      x: { grid: { display: false }, ticks: { color: text, maxRotation: 0, autoSkipPadding: 12 } },
      y: {
        beginAtZero: true,
        border: { display: false },
        grid: { color: grid },
        ticks: { color: text, maxTicksLimit: 5, callback: (value: string | number) => formatCurrency(Number(value)) },
      },
    },
    plugins: {
      legend: { display: false },
      tooltip: {
        displayColors: false,
        callbacks: {
          title: (items: TooltipItem<'bar'>[]) => props.data[items[0].dataIndex].date,
          label: (item: TooltipItem<'bar'>) => {
            const day = props.data[item.dataIndex]
            return [
              `${t('agent.revenue')}: ${formatCurrency(day.revenue)}`,
              `${t('agent.cost')}: ${formatCurrency(day.cost)}`,
              `${t('agent.profit')}: ${formatCurrency(day.profit)}`,
            ]
          },
        },
      },
    },
  }
})
</script>
