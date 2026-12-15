import { mount } from '@vue/test-utils'
import ConsensusPanel from '@/views/blockchain/ConsensusPanel.vue'

const sample = () => ({
  config: {
    type: 'mpbft',
    channel: 'mychannel',
    state: 'STATE_NORMAL',
    configBlock: 893,
    members: Array.from({ length: 16 }, (_, i) => ({ id: i + 1 })),
    groups: [
      [1, 5, 9, 13],
      [2, 6, 10, 14],
      [3, 7, 11, 15],
      [4, 8, 12, 16]
    ],
    epoch: 1,
    quorum: 11,
    faults: 5,
    groupInterval: 5,
    primaryInterval: 10
  },
  scoring: {
    initial: 100,
    maximum: 10000,
    weights: { history: 35, participation: 25, honesty: 30, transactions: 10 }
  },
  observation: {
    online: 16,
    agreeing: Array.from({ length: 16 }, (_, i) => i + 1),
    nodes: Array.from({ length: 16 }, (_, i) => ({ id: i + 1, online: true })),
    snapshot: {
      view: 0,
      election: {
        sequence: 900,
        primary: 5,
        leaders: [5, 6, 7, 8],
        groups: [
          [1, 5, 9, 13],
          [2, 6, 10, 14],
          [3, 7, 11, 15],
          [4, 8, 12, 16]
        ]
      },
      scores: Array.from({ length: 16 }, (_, i) => ({ id: i + 1, score: 120 + i })),
      electionWeights: { 5: 77 },
      dimensions: { 5: { history: 80, participation: 90, honesty: 100, transactions: 80 } }
    }
  },
  proof: {
    verified: true,
    number: 899,
    hash: 'a'.repeat(64),
    voters: Array.from({ length: 11 }, (_, i) => i + 1),
    quorum: 11,
    blsBytes: 48
  }
})
const render = (data) =>
  mount(ConsensusPanel, {
    props: { data },
    global: { stubs: { RouterLink: { props: ['to'], template: '<a :href="to"><slot /></a>' } } }
  })

describe('consensus observations', () => {
  it('renders the supplied groups, primary and frozen election weight', () => {
    const wrapper = render(sample())
    expect(wrapper.findAll('.consensus-group')).toHaveLength(4)
    expect(wrapper.findAll('.consensus-node')).toHaveLength(16)
    expect(wrapper.find('.consensus-node.primary').text()).toContain('N5')
    expect(wrapper.find('.consensus-node.primary').text()).toContain('124')
    expect(wrapper.find('.consensus-proof').text()).toContain('11 个有效节点签名')
    expect(wrapper.find('.consensus-score-table').text()).toContain('77')
  })
  it('does not invent live scores or an election when quorum observation is missing', () => {
    const data = sample()
    data.observation = { online: 8, agreeing: [], nodes: [], message: '尚未取得法定节点的一致观测' }
    const wrapper = render(data)
    expect(wrapper.findAll('.consensus-node.primary')).toHaveLength(0)
    expect(wrapper.find('.consensus-score-table').exists()).toBe(false)
    expect(wrapper.text()).toContain('等待观测')
    expect(wrapper.text()).toContain('尚未取得法定节点的一致观测')
  })
})
