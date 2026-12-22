import type { AutomationInput } from '@/api/automation'
import type { ScheduleForm } from '@/utils/automationSchedule'

/**
 * Fields the editor can prefill when a sample is applied. This is a draft,
 * not an Automation: saving still goes through createAutomation, so the user
 * can review every field (including the schedule) before anything is created.
 */
export interface AutomationSamplePrefill {
  form: Partial<AutomationInput>
  schedule: Partial<ScheduleForm>
  timezone?: string
  maxMinutes?: number
  /** KB names resolved to this workspace's IDs when the sample is applied. */
  knowledgeBaseNames?: string[]
}

/** The sample knowledge base, by name so IDs stay environment-independent. */
export const SAMPLE_KB_NAME = '问答'

export interface AutomationSample {
  id: string
  /** i18n key under automation.samples.<id>.name / .desc / .schedule */
  key: string
  prefill: AutomationSamplePrefill
}

const READ_ONLY_DRAFT: AutomationSamplePrefill['form'] = {
  session_mode: 'per_run',
  carry_last_result: false,
  misfire_policy: 'skip',
  overlap_policy: 'skip',
  access_level: 'read_only',
  notify_on_success: false,
}

/** Concrete, executable samples for the texturing-process knowledge base. */
export const AUTOMATION_SAMPLES: AutomationSample[] = [
  {
    id: 'daily-qa-check',
    key: 'dailyQaCheck',
    prefill: {
      knowledgeBaseNames: [SAMPLE_KB_NAME],
      form: {
        ...READ_ONLY_DRAFT,
        instruction: [
          '在知识库「问答」中执行每日工艺问答巡检：',
          '1. 依次提出三个代表性问题：①0.5 dtex 超细丙纶后纺加弹工艺的关键温度与拉伸比；②PBT-DTY 加弹记忆丝的假捻张力与 D/Y 比取值；③POY 原丝在加弹机过尾断头的主要原因。',
          '2. 每题记录：问题、答案要点（不超过 5 条）、正文引用条数、引用资料名称。',
          '3. 判定异常：答案为空、正文引用条数为 0，或引用来自非指定资料时标为「异常」并写明具体表现。',
          '4. 输出 Markdown 表格（问题 / 答案要点 / 引用条数 / 来源 / 状态），末尾给出「正常 N 题、异常 M 题」汇总。',
          '只做只读问答与记录，不修改、上传或重新解析任何资料。',
        ].join('\n'),
      },
      schedule: { kind: 'daily', hour: 9, minute: 0 },
      timezone: 'Asia/Shanghai',
      maxMinutes: 30,
    },
  },
  {
    id: 'weekly-parse-report',
    key: 'weeklyParseReport',
    prefill: {
      knowledgeBaseNames: [SAMPLE_KB_NAME],
      form: {
        ...READ_ONLY_DRAFT,
        instruction: [
          '为知识库「问答」生成本周文档解析状态周报：',
          '1. 列出库内全部文档的名称、解析状态、分块数量与最近更新时间。',
          '2. 单独列出解析失败、待解析或分块数为 0 的文档，并说明可能原因。',
          '3. 核对三篇现行资料（0.5+dtex超细丙纶后纺加弹工艺研究.pdf、PBT-DTY加弹记忆丝开发及工艺探讨.pdf、POY原丝在加弹机过尾断头原因分析.pdf）是否均为已完成且有分块；缺哪一篇就明确写出名称。',
          '4. 输出「文档清单 / 异常清单 / 三篇现行资料核对」三段，并附一句话结论。',
          '只做只读检查，不重新解析、不上传、不删除任何文档。',
        ].join('\n'),
      },
      schedule: { kind: 'weekly', days: [1], hour: 8, minute: 30 },
      timezone: 'Asia/Shanghai',
      maxMinutes: 30,
    },
  },
  {
    id: 'defect-digest',
    key: 'defectDigest',
    prefill: {
      knowledgeBaseNames: [SAMPLE_KB_NAME],
      form: {
        ...READ_ONLY_DRAFT,
        instruction: [
          '基于知识库「问答」汇总加弹工艺缺陷要点：',
          '1. 分别从三篇现行资料中检索毛丝、绊丝、过尾断头与假捻张力的成因、关键工艺参数及调整方向，逐条注明来源资料名称。',
          '2. 明确区分毛丝与绊丝，不要把两者的设备排查内容混用；涉及加工速度、拉伸比、假捻张力、D/Y 比和网络气压时给出资料中的具体数值或方向。',
          '3. 按「缺陷现象 / 主要成因 / 关键参数 / 调整方向 / 来源」输出表格，末尾列出资料之间结论不一致或证据不足的条目。',
          '4. 没有原文证据的结论不要写入，标为「待补充证据」。',
          '只做只读检索与汇总，不修改知识库或文档。',
        ].join('\n'),
      },
      schedule: { kind: 'weekdays', hour: 18, minute: 0 },
      timezone: 'Asia/Shanghai',
      maxMinutes: 30,
    },
  },
]
