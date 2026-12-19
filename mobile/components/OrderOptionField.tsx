import { useState } from 'react'
import { Keyboard, Pressable, ScrollView, StyleSheet, Text, View } from 'react-native'
import type { StyleProp, ViewStyle } from 'react-native'
import { Ionicons } from '@expo/vector-icons'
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

export type OrderOptionName = keyof typeof FIELDS
const SCROLL_TRACK_INSET = 6

interface Props {
  field: OrderOptionName
  value: string
  onChange: (value: string) => void
  activeField: OrderOptionName | null
  onActiveFieldChange: (field: OrderOptionName | null) => void
  style?: StyleProp<ViewStyle>
}

export function OrderOptionField({ field, value, onChange, activeField, onActiveFieldChange, style }: Props) {
  const [viewportHeight, setViewportHeight] = useState(0)
  const [contentHeight, setContentHeight] = useState(0)
  const [scrollOffset, setScrollOffset] = useState(0)
  const open = activeField === field
  const { label, options } = FIELDS[field]
  const selectedLabel = options.find(option => option.value === value)?.label ?? value
  const priorityColor = field === 'priority' ? PRIORITY_META[value]?.color : undefined
  const scrollRange = contentHeight - viewportHeight
  const trackHeight = viewportHeight - 2 * SCROLL_TRACK_INSET
  const showScrollbar = trackHeight > 0 && scrollRange > 1
  const thumbHeight = showScrollbar ? Math.min(trackHeight, Math.max(18, trackHeight * viewportHeight / contentHeight)) : 0
  const thumbTop = showScrollbar ? (trackHeight - thumbHeight) * Math.min(1, Math.max(0, scrollOffset / scrollRange)) : 0

  return (
    <>
      <Pressable
        accessibilityRole="button"
        accessibilityLabel={label}
        accessibilityValue={{ text: selectedLabel }}
        accessibilityState={{ expanded: open }}
        onPress={() => {
          Keyboard.dismiss()
          if (!open) setScrollOffset(0)
          onActiveFieldChange(open ? null : field)
        }}
        style={({ pressed }) => [style, S.trigger, open && S.triggerOpen, pressed && S.pressed]}
      >
        {priorityColor && <View style={[S.dot, { backgroundColor: priorityColor }]} />}
        <Text numberOfLines={1} style={S.triggerText}>{selectedLabel}</Text>
        <Ionicons name={open ? 'chevron-up' : 'chevron-down'} size={16} color="#64748B" />
      </Pressable>

      {open && (
        <View style={S.list}>
          <ScrollView
            accessibilityLabel={`${label} options`}
            nestedScrollEnabled
            keyboardShouldPersistTaps="handled"
            showsVerticalScrollIndicator={false}
            onLayout={event => setViewportHeight(event.nativeEvent.layout.height)}
            onContentSizeChange={(_, height) => setContentHeight(height)}
            onScroll={event => setScrollOffset(event.nativeEvent.contentOffset.y)}
            scrollEventThrottle={32}
            style={S.scroll}
            contentContainerStyle={[S.listContent, showScrollbar && S.listContentWithScrollbar]}
          >
            {options.map(option => {
              const selected = value === option.value
              return (
                <Pressable
                  key={option.value}
                  accessibilityRole="radio"
                  accessibilityState={{ checked: selected }}
                  onPress={() => {
                    onChange(option.value)
                    onActiveFieldChange(null)
                  }}
                  style={({ pressed }) => [S.row, selected && S.selected, pressed && S.pressed]}
                >
                  {'color' in option && <View style={[S.dot, { backgroundColor: option.color }]} />}
                  <Text style={[S.rowText, selected && S.selectedText]}>{option.label}</Text>
                  {selected && <Ionicons name="checkmark" size={16} color="#4F46E5" />}
                </Pressable>
              )
            })}
          </ScrollView>
          {showScrollbar && (
            <View pointerEvents="none" style={S.scrollTrack}>
              <View style={[S.scrollThumb, { height: thumbHeight, top: thumbTop }]} />
            </View>
          )}
        </View>
      )}
    </>
  )
}

const S = StyleSheet.create({
  trigger: { minHeight: 52, flexDirection: 'row', alignItems: 'center', gap: 8 },
  triggerOpen: { borderColor: '#A5B4FC' },
  triggerText: { flex: 1, fontSize: 15, fontWeight: '500', color: '#0F172A' },
  dot: { width: 8, height: 8, borderRadius: 4 },
  list: { marginTop: 6, borderWidth: 1, borderColor: '#E2E8F0', borderRadius: 12, backgroundColor: '#FFFFFF', overflow: 'hidden' },
  scroll: { flexGrow: 0, maxHeight: 184 },
  listContent: { padding: 4 },
  listContentWithScrollbar: { paddingRight: 14 },
  scrollTrack: { position: 'absolute', top: SCROLL_TRACK_INSET, bottom: SCROLL_TRACK_INSET, right: 4, width: 4, borderRadius: 2, backgroundColor: '#E2E8F0' },
  scrollThumb: { position: 'absolute', width: '100%', borderRadius: 2, backgroundColor: '#64748B' },
  row: { minHeight: 44, flexDirection: 'row', alignItems: 'center', gap: 7, paddingHorizontal: 8, paddingVertical: 8, borderRadius: 8 },
  rowText: { flex: 1, fontSize: 14, fontWeight: '500', color: '#334155' },
  selected: { backgroundColor: '#EEF2FF' },
  selectedText: { color: '#3730A3', fontWeight: '700' },
  pressed: { opacity: 0.7 },
})
