import { useState } from 'react'
import { Keyboard, Modal, Pressable, ScrollView, StyleSheet, Text, View, useWindowDimensions } from 'react-native'
import type { StyleProp, ViewStyle } from 'react-native'
import { Ionicons } from '@expo/vector-icons'
import { useSafeAreaInsets } from 'react-native-safe-area-context'
import { PRIORITY_META, PRIORITY_OPTIONS } from '../constants/orderPriority'

const SOURCE_OPTIONS = [
  { value: '', label: 'None' },
  { value: 'amazon', label: 'Amazon' },
  { value: 'b2b', label: 'B2B' },
  { value: 'store', label: 'Store' },
  { value: 'whatsapp', label: 'WhatsApp' },
  { value: 'online', label: 'Online' },
  { value: 'google_ads', label: 'Google Ads' },
  { value: 'insta_ads', label: 'Insta Ads' },
  { value: 'meta', label: 'Meta' },
]

const FIELDS = {
  source: { label: 'Order Source', options: SOURCE_OPTIONS },
  priority: {
    label: 'Priority',
    options: PRIORITY_OPTIONS.map(value => ({ value, ...PRIORITY_META[value] })),
  },
}

interface Props {
  field: keyof typeof FIELDS
  value: string
  onChange: (value: string) => void
  style?: StyleProp<ViewStyle>
}

export function OrderOptionField({ field, value, onChange, style }: Props) {
  const [open, setOpen] = useState(false)
  const { bottom } = useSafeAreaInsets()
  const { height } = useWindowDimensions()
  const { label, options } = FIELDS[field]
  const selectedLabel = options.find(option => option.value === value)?.label ?? value
  const priorityColor = field === 'priority' ? PRIORITY_META[value]?.color : undefined

  return (
    <>
      <Pressable
        accessibilityRole="button"
        accessibilityLabel={label}
        accessibilityValue={{ text: selectedLabel }}
        accessibilityState={{ expanded: open }}
        onPress={() => {
          Keyboard.dismiss()
          setOpen(true)
        }}
        style={({ pressed }) => [style, S.trigger, pressed && S.pressed]}
      >
        {priorityColor && <View style={[S.dot, { backgroundColor: priorityColor }]} />}
        <Text numberOfLines={1} style={S.triggerText}>{selectedLabel}</Text>
        <Ionicons name="chevron-down" size={16} color="#64748B" />
      </Pressable>

      {open && (
        <Modal visible transparent animationType="fade" onRequestClose={() => setOpen(false)}>
          <View style={S.overlay}>
            <Pressable style={StyleSheet.absoluteFill} accessible={false} onPress={() => setOpen(false)} />
            <View accessibilityViewIsModal style={[S.sheet, { maxHeight: height * 0.8, paddingBottom: Math.max(bottom, 16) }]}>
              <View style={S.header}>
                <Text accessibilityRole="header" style={S.title}>{label}</Text>
                <Pressable accessibilityRole="button" accessibilityLabel={`Close ${label}`} onPress={() => setOpen(false)} style={S.close}>
                  <Ionicons name="close" size={22} color="#475569" />
                </Pressable>
              </View>
              <ScrollView style={S.list}>
                {options.map(option => {
                  const selected = value === option.value
                  return (
                    <Pressable
                      key={option.value}
                      accessibilityRole="radio"
                      accessibilityState={{ checked: selected }}
                      onPress={() => {
                        onChange(option.value)
                        setOpen(false)
                      }}
                      style={({ pressed }) => [S.row, selected && S.selected, pressed && S.pressed]}
                    >
                      {'color' in option && <View style={[S.dot, { backgroundColor: option.color }]} />}
                      <Text style={[S.rowText, selected && S.selectedText]}>{option.label}</Text>
                      {selected && <Ionicons name="checkmark" size={20} color="#4F46E5" />}
                    </Pressable>
                  )
                })}
              </ScrollView>
            </View>
          </View>
        </Modal>
      )}
    </>
  )
}

const S = StyleSheet.create({
  trigger: { minHeight: 52, flexDirection: 'row', alignItems: 'center', gap: 8 },
  triggerText: { flex: 1, fontSize: 15, fontWeight: '500', color: '#0F172A' },
  dot: { width: 8, height: 8, borderRadius: 4 },
  overlay: { flex: 1, justifyContent: 'flex-end', backgroundColor: 'rgba(15,23,42,0.42)' },
  sheet: { backgroundColor: '#FFFFFF', borderTopLeftRadius: 24, borderTopRightRadius: 24, paddingHorizontal: 20, paddingTop: 12 },
  header: { flexDirection: 'row', alignItems: 'center', justifyContent: 'space-between', marginBottom: 8 },
  title: { flex: 1, fontSize: 18, fontWeight: '800', color: '#0F172A' },
  close: { width: 44, height: 44, alignItems: 'center', justifyContent: 'center' },
  list: { flexGrow: 0, flexShrink: 1 },
  row: { minHeight: 48, flexDirection: 'row', alignItems: 'center', gap: 12, paddingHorizontal: 14, paddingVertical: 10, borderRadius: 10 },
  rowText: { flex: 1, fontSize: 16, fontWeight: '500', color: '#334155' },
  selected: { backgroundColor: '#EEF2FF' },
  selectedText: { color: '#3730A3', fontWeight: '700' },
  pressed: { opacity: 0.7 },
})
