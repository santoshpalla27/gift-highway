import type { Dispatch, SetStateAction } from 'react'
import { Keyboard, Pressable, StyleSheet, Text, View } from 'react-native'
import type { StyleProp, ViewStyle } from 'react-native'
import { Ionicons } from '@expo/vector-icons'
import type { UserOption } from '../services/orderService'
import { OrderDropdownList } from './OrderDropdownList'

interface Props {
  users: UserOption[]
  assignedTo: string[]
  onChange: Dispatch<SetStateAction<string[]>>
  open: boolean
  onOpenChange: (open: boolean) => void
  style?: StyleProp<ViewStyle>
}

export function OrderAssigneeField({ users, assignedTo, onChange, open, onOpenChange, style }: Props) {
  const selectedIds = new Set(assignedTo)
  const visibleNames = users.filter(user => selectedIds.has(user.id)).slice(0, 2)
  const extraCount = selectedIds.size - visibleNames.length
  const selectedCount = `${selectedIds.size} selected`
  const summary = visibleNames.map(user => user.name.trim().split(/\s+/)[0]).join(', ')
    || (selectedIds.size > 0 ? selectedCount : 'Unassigned')

  return (
    <>
      <Pressable
        accessibilityRole="button"
        accessibilityLabel="Assign To"
        accessibilityValue={{ text: selectedIds.size > 0 ? selectedCount : 'Unassigned' }}
        accessibilityState={{ expanded: open }}
        onPress={() => {
          Keyboard.dismiss()
          onOpenChange(!open)
        }}
        style={({ pressed }) => [style, S.trigger, open && S.triggerOpen, pressed && S.pressed]}
      >
        <Text numberOfLines={1} style={[S.summary, selectedIds.size === 0 && S.placeholder]}>{summary}</Text>
        {visibleNames.length > 0 && extraCount > 0 && <Text style={S.extraCount}>+{extraCount}</Text>}
        <Ionicons name={open ? 'chevron-up' : 'chevron-down'} size={16} color="#64748B" />
      </Pressable>
      {open && (
        <View style={S.panel}>
          <OrderDropdownList label="Assignee options" maxHeight={140}>
            {users.length === 0 && <Text style={S.empty}>No assignees available</Text>}
            {users.map(user => {
              const selected = selectedIds.has(user.id)
              return (
                <Pressable
                  key={user.id}
                  accessibilityRole="checkbox"
                  accessibilityState={{ checked: selected }}
                  onPress={() => onChange(previous => previous.includes(user.id)
                    ? previous.filter(id => id !== user.id)
                    : [...previous, user.id])}
                  style={({ pressed }) => [S.row, selected && S.selected, pressed && S.pressed]}
                >
                  <Text style={[S.rowText, selected && S.selectedText]}>{user.name}</Text>
                  <Ionicons name={selected ? 'checkbox' : 'square-outline'} size={20} color={selected ? '#4F46E5' : '#64748B'} />
                </Pressable>
              )
            })}
          </OrderDropdownList>
          <View style={S.actions}>
            <Text accessibilityLiveRegion="polite" style={S.count}>{selectedCount}</Text>
            <Pressable
              accessibilityRole="button"
              accessibilityState={{ disabled: selectedIds.size === 0 }}
              disabled={selectedIds.size === 0}
              onPress={() => onChange([])}
              style={({ pressed }) => [S.action, selectedIds.size === 0 && S.disabled, pressed && S.pressed]}
            >
              <Text style={S.clearText}>Clear all</Text>
            </Pressable>
            <Pressable accessibilityRole="button" onPress={() => onOpenChange(false)} style={({ pressed }) => [S.action, pressed && S.pressed]}>
              <Text style={S.doneText}>Done</Text>
            </Pressable>
          </View>
        </View>
      )}
    </>
  )
}

const S = StyleSheet.create({
  trigger: { minHeight: 52, flexDirection: 'row', alignItems: 'center', gap: 8 },
  triggerOpen: { borderColor: '#A5B4FC' },
  summary: { flex: 1, fontSize: 15, fontWeight: '500', color: '#0F172A' },
  placeholder: { color: '#64748B' },
  extraCount: { color: '#4338CA', backgroundColor: '#EEF2FF', paddingHorizontal: 8, paddingVertical: 3, borderRadius: 10, fontSize: 12, fontWeight: '700' },
  panel: { marginTop: 6, borderWidth: 1, borderColor: '#E2E8F0', borderRadius: 12, backgroundColor: '#FFFFFF', overflow: 'hidden' },
  row: { minHeight: 44, flexDirection: 'row', alignItems: 'center', gap: 8, paddingHorizontal: 10, paddingVertical: 8, borderRadius: 8 },
  rowText: { flex: 1, fontSize: 14, fontWeight: '500', color: '#334155' },
  selected: { backgroundColor: '#EEF2FF' },
  selectedText: { color: '#3730A3', fontWeight: '700' },
  empty: { padding: 10, color: '#64748B', fontSize: 14 },
  actions: { borderTopWidth: 1, borderTopColor: '#E2E8F0', paddingHorizontal: 8, flexDirection: 'row', flexWrap: 'wrap', alignItems: 'center' },
  count: { flexGrow: 1, color: '#475569', fontSize: 13, paddingHorizontal: 4 },
  action: { minHeight: 44, minWidth: 44, paddingHorizontal: 8, justifyContent: 'center', alignItems: 'center' },
  clearText: { color: '#475569', fontSize: 13, fontWeight: '600' },
  doneText: { color: '#4338CA', fontSize: 13, fontWeight: '800' },
  disabled: { opacity: 0.45 },
  pressed: { opacity: 0.7 },
})
