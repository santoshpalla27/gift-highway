import { useEffect, useState } from 'react'
import { Keyboard, Modal, ScrollView, StyleSheet, Text, TouchableOpacity, View } from 'react-native'
import { Ionicons } from '@expo/vector-icons'
import type { useBulkOrders } from '../hooks/useBulkOrders'

type BulkOrders = ReturnType<typeof useBulkOrders>

const COPY = {
  archive: {
    button: 'Move to Trash', title: (count: number) => `Move ${count} ${count === 1 ? 'order' : 'orders'} to Trash?`,
    description: 'The selected orders will disappear from active lists. An admin can restore them.',
    progress: 'Moving orders to Trash', color: '#4338CA', tint: '#EEF2FF',
  },
  restore: {
    button: 'Restore selected', title: (count: number) => `Restore ${count} ${count === 1 ? 'order' : 'orders'}?`,
    description: 'The selected orders will return to the active lists with their existing status and assignments.',
    progress: 'Restoring orders', color: '#047857', tint: '#ECFDF5',
  },
  'permanent-delete': {
    button: 'Delete permanently', title: (count: number) => `Permanently delete ${count} ${count === 1 ? 'order' : 'orders'}?`,
    description: 'The selected orders and their attachments will be permanently removed from the app. This action cannot be undone.',
    progress: 'Permanently deleting orders', color: '#B91C1C', tint: '#FEF2F2',
  },
}

export function BulkOrderSelectButton({ bulk, disabled }: { bulk: BulkOrders; disabled?: boolean }) {
  if (bulk.selecting) return null
  const unavailable = disabled || !bulk.loadedCount || !!bulk.result?.needsRefresh || !!bulk.progress
  return (
    <TouchableOpacity
      accessibilityRole="button"
      accessibilityLabel={bulk.actions.includes('restore') ? 'Select orders in Trash' : 'Select orders to move to Trash'}
      disabled={unavailable}
      onPress={() => { Keyboard.dismiss(); bulk.start() }}
      style={[S.select, unavailable && S.disabled]}
    >
      <Ionicons name="checkbox-outline" size={15} color="#4338CA" />
      <Text style={S.selectText}>Select</Text>
    </TouchableOpacity>
  )
}

export function BulkOrderCheckbox({ checked }: { checked: boolean }) {
  return (
    <View accessible={false} importantForAccessibility="no">
      <Ionicons name={checked ? 'checkbox' : 'square-outline'} size={22} color={checked ? '#4F46E5' : '#64748B'} />
    </View>
  )
}

export function BulkOrderControls({ bulk }: { bulk: BulkOrders }) {
  const [detailsOpen, setDetailsOpen] = useState(false)
  const copy = bulk.reviewAction && COPY[bulk.reviewAction]
  const progress = bulk.progress
  const confirmDisabled = !bulk.count || !bulk.online || bulk.result?.needsRefresh
  const percent = progress ? Math.floor(progress.processed * 100 / progress.total) : 0

  useEffect(() => { setDetailsOpen(false) }, [bulk.result?.issues])

  return (
    <>
      {(bulk.selecting || bulk.result) && (
        <View style={S.footer}>
          {bulk.result && (
            <View style={S.result}>
              <View style={S.resultHeading}>
                <Text accessibilityLiveRegion="polite" style={[S.resultText, { flex: 1 }]}>{bulk.result.message}</Text>
                {!bulk.result.needsRefresh && (
                  <TouchableOpacity accessibilityRole="button" accessibilityLabel="Dismiss result" onPress={bulk.dismissResult}
                    hitSlop={8} style={S.dismiss}>
                    <Ionicons name="close" size={16} color="#64748B" />
                  </TouchableOpacity>
                )}
              </View>
              {bulk.result.needsRefresh && (
                <TouchableOpacity accessibilityRole="button" disabled={!bulk.online || bulk.refreshing}
                  style={[S.link, (!bulk.online || bulk.refreshing) && S.disabled]} onPress={bulk.refreshList}>
                  <Text style={S.linkText}>{bulk.refreshing ? 'Refreshing…' : 'Refresh list before retrying'}</Text>
                </TouchableOpacity>
              )}
              {bulk.result.issues.length > 0 && (
                <>
                  <TouchableOpacity accessibilityRole="button" accessibilityState={{ expanded: detailsOpen }}
                    style={S.link} onPress={() => setDetailsOpen(open => !open)}>
                    <Text style={S.linkText}>{detailsOpen ? 'Hide details' : 'View details'}</Text>
                  </TouchableOpacity>
                  {detailsOpen && (
                    <ScrollView style={S.details} nestedScrollEnabled>
                      {bulk.result.issues.map(issue => (
                        <View key={issue.orderNumber} style={S.issue}>
                          <Text style={S.resultText}><Text style={S.strong}>Order #{issue.orderNumber} </Text>{issue.reason}</Text>
                          {issue.reference && <Text selectable style={S.reference}>Log reference {issue.reference}</Text>}
                        </View>
                      ))}
                    </ScrollView>
                  )}
                </>
              )}
            </View>
          )}
          {bulk.selecting && (
            <>
              <View style={S.toolbar}>
                <Text accessibilityLiveRegion="polite" style={S.count}>{bulk.count} selected</Text>
                <TouchableOpacity accessibilityRole="button" disabled={!bulk.loadedCount || !!progress}
                  onPress={bulk.toggleLoaded} style={[S.link, !bulk.loadedCount && S.disabled]}>
                  <Text style={S.linkText}>{bulk.allLoadedSelected ? 'Clear loaded orders' : 'Select loaded orders'}</Text>
                </TouchableOpacity>
              </View>
              <View style={S.actions}>
                <TouchableOpacity accessibilityRole="button" disabled={!!progress} onPress={bulk.cancel} style={S.cancel}>
                  <Text style={S.cancelText}>Cancel</Text>
                </TouchableOpacity>
                {bulk.actions.map(action => (
                  <TouchableOpacity key={action} accessibilityRole="button" disabled={!!confirmDisabled || !!progress}
                    onPress={() => bulk.review(action)}
                    style={[S.primary, { backgroundColor: COPY[action].color }, (confirmDisabled || progress) && S.disabled]}>
                    <Text style={S.primaryText}>{COPY[action].button}</Text>
                  </TouchableOpacity>
                ))}
              </View>
              {!bulk.online && <Text style={S.offline}>Reconnect to make changes.</Text>}
            </>
          )}
        </View>
      )}
      {copy && (
        <Modal visible transparent animationType="fade" onRequestClose={bulk.closeReview}>
          <View style={S.backdrop}>
            <View accessibilityViewIsModal style={S.dialog}>
              <Text accessibilityRole="header" style={S.title}>{progress ? copy.progress : copy.title(bulk.count)}</Text>
              {progress ? (
                <View style={[S.progressPanel, { backgroundColor: copy.tint }]}>
                  <View style={S.toolbar}>
                    <Text accessibilityLiveRegion="polite" style={S.resultText}>{progress.processed} of {progress.total} processed</Text>
                    <Text style={[S.percent, { color: copy.color }]}>{percent}%</Text>
                  </View>
                  <View accessibilityRole="progressbar" accessibilityLabel="Orders processed"
                    accessibilityValue={{ min: 0, max: progress.total, now: progress.processed }} style={S.track}>
                    <View style={[S.fill, { width: `${percent}%`, backgroundColor: copy.color }]} />
                  </View>
                  {progress.refreshing && <Text style={S.reference}>Refreshing list…</Text>}
                </View>
              ) : (
                <>
                  <Text style={S.description}>{copy.description}</Text>
                  <View style={S.actions}>
                    <TouchableOpacity accessibilityRole="button" onPress={bulk.closeReview} style={S.cancel}>
                      <Text style={S.cancelText}>Cancel</Text>
                    </TouchableOpacity>
                    <TouchableOpacity accessibilityRole="button" disabled={!!confirmDisabled} onPress={bulk.confirm}
                      style={[S.primary, { backgroundColor: copy.color }, confirmDisabled && S.disabled]}>
                      <Text style={S.primaryText}>{copy.button}</Text>
                    </TouchableOpacity>
                  </View>
                </>
              )}
            </View>
          </View>
        </Modal>
      )}
    </>
  )
}

const S = StyleSheet.create({
  select: { minHeight: 40, flexDirection: 'row', alignItems: 'center', gap: 5, paddingHorizontal: 10, borderRadius: 9, borderWidth: 1, borderColor: '#C7D2FE', backgroundColor: '#EEF2FF' },
  selectText: { color: '#4338CA', fontSize: 13, fontWeight: '700' },
  disabled: { opacity: 0.45 },
  footer: { paddingHorizontal: 16, paddingVertical: 8, backgroundColor: '#FFFFFF', borderTopWidth: 1, borderTopColor: '#E2E8F0', gap: 4 },
  toolbar: { flexDirection: 'row', alignItems: 'center', justifyContent: 'space-between', flexWrap: 'wrap', gap: 8 },
  count: { color: '#0F172A', fontSize: 14, fontWeight: '700' },
  link: { minHeight: 36, justifyContent: 'center', alignSelf: 'flex-start' },
  linkText: { color: '#4338CA', fontSize: 13, fontWeight: '700' },
  actions: { flexDirection: 'row', gap: 8, flexWrap: 'wrap' },
  cancel: { minHeight: 44, paddingHorizontal: 15, alignItems: 'center', justifyContent: 'center', borderWidth: 1, borderColor: '#E2E8F0', borderRadius: 10, backgroundColor: '#FFFFFF' },
  cancelText: { color: '#334155', fontSize: 14, fontWeight: '600' },
  primary: { flex: 1, minHeight: 44, paddingHorizontal: 12, alignItems: 'center', justifyContent: 'center', borderRadius: 10 },
  primaryText: { color: '#FFFFFF', fontSize: 14, fontWeight: '700', textAlign: 'center' },
  result: { backgroundColor: '#F8FAFC', borderRadius: 9, paddingHorizontal: 10, paddingVertical: 6 },
  resultHeading: { flexDirection: 'row', alignItems: 'flex-start', gap: 6 },
  dismiss: { minWidth: 28, minHeight: 28, alignItems: 'center', justifyContent: 'center' },
  resultText: { fontSize: 13, color: '#334155' },
  details: { maxHeight: 116 },
  issue: { paddingBottom: 6 },
  strong: { fontWeight: '700' },
  reference: { marginTop: 4, fontSize: 11, color: '#64748B' },
  offline: { fontSize: 12, color: '#9A3412' },
  backdrop: { flex: 1, justifyContent: 'center', alignItems: 'center', paddingHorizontal: 24, backgroundColor: 'rgba(15, 23, 42, 0.5)' },
  dialog: { width: '100%', maxWidth: 410, padding: 20, borderRadius: 18, backgroundColor: '#FFFFFF' },
  title: { color: '#0F172A', fontSize: 18, fontWeight: '800' },
  description: { marginTop: 8, marginBottom: 18, color: '#475569', fontSize: 14, lineHeight: 20 },
  progressPanel: { marginTop: 14, borderRadius: 12, padding: 12 },
  percent: { fontSize: 14, fontWeight: '800' },
  track: { marginTop: 8, height: 8, borderRadius: 10, backgroundColor: 'rgba(100,116,139,0.22)', overflow: 'hidden' },
  fill: { height: '100%', borderRadius: 10 },
})
