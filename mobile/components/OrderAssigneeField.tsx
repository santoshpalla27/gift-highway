import type { Dispatch, SetStateAction } from 'react'
import { StyleSheet, Text, TouchableOpacity, View } from 'react-native'
import { Ionicons } from '@expo/vector-icons'
import type { UserOption } from '../services/orderService'

interface Props {
  users: UserOption[]
  assignedTo: string[]
  onChange: Dispatch<SetStateAction<string[]>>
  open: boolean
  onOpenChange: (open: boolean) => void
}

export function OrderAssigneeField({ users, assignedTo, onChange, open, onOpenChange }: Props) {
  const unassigned = assignedTo.length === 0
  const summary = unassigned
    ? '— Unassigned —'
    : users.filter(user => assignedTo.includes(user.id)).map(user => user.name.split(' ')[0]).join(', ')
      || `${assignedTo.length} selected`

  return (
    <>
      <TouchableOpacity
        style={S.trigger}
        accessibilityRole="button"
        accessibilityLabel="Assign To"
        accessibilityValue={{ text: summary }}
        accessibilityState={{ expanded: open }}
        onPress={() => onOpenChange(!open)}
      >
        <Text numberOfLines={1} style={[S.summary, unassigned && S.placeholder]}>{summary}</Text>
        <Ionicons name={open ? 'chevron-up' : 'chevron-down'} size={18} color="#94A3B8" />
      </TouchableOpacity>
      {open && (
        <View style={S.list}>
          <TouchableOpacity
            style={[S.row, unassigned && S.activeRow]}
            accessibilityRole="checkbox"
            accessibilityState={{ checked: unassigned }}
            onPress={() => onChange([])}
          >
            <Text style={[S.rowText, unassigned && S.activeText]}>— Unassigned —</Text>
            {unassigned && <Ionicons name="checkmark-circle" size={18} color="#0F172A" />}
          </TouchableOpacity>
          {users.map(user => {
            const selected = assignedTo.includes(user.id)
            return (
              <TouchableOpacity
                key={user.id}
                accessibilityRole="checkbox"
                accessibilityState={{ checked: selected }}
                onPress={() => onChange(previous => previous.includes(user.id)
                  ? previous.filter(id => id !== user.id)
                  : [...previous, user.id])}
                style={[S.row, selected && S.activeRow]}
              >
                <Text style={[S.rowText, selected && S.activeText]}>{user.name}</Text>
                <Ionicons name={selected ? 'checkbox' : 'square-outline'} size={20} color={selected ? '#0F172A' : '#CBD5E1'} />
              </TouchableOpacity>
            )
          })}
        </View>
      )}
    </>
  )
}

const S = StyleSheet.create({
  trigger: {
    backgroundColor: '#FFFFFF', borderWidth: 1, borderColor: '#E5E7EB', borderRadius: 12,
    paddingHorizontal: 16, paddingVertical: 14, flexDirection: 'row', alignItems: 'center',
    shadowColor: '#000', shadowOffset: { width: 0, height: 1 }, shadowOpacity: 0.02, shadowRadius: 3, elevation: 1,
  },
  summary: { flex: 1, marginRight: 8, fontSize: 15, color: '#0F172A' },
  placeholder: { color: '#94A3B8' },
  list: { borderWidth: 1, borderColor: '#F3F4F6', borderRadius: 16, overflow: 'hidden', backgroundColor: '#FFFFFF', marginTop: 10 },
  row: {
    flexDirection: 'row', alignItems: 'center', gap: 8, justifyContent: 'space-between', paddingHorizontal: 16,
    paddingVertical: 16, borderBottomWidth: 1, borderBottomColor: '#F9FAFB',
  },
  activeRow: { backgroundColor: '#F8FAFC' },
  rowText: { flex: 1, fontSize: 15, color: '#374151', fontWeight: '500' },
  activeText: { color: '#0F172A', fontWeight: '700' },
})
