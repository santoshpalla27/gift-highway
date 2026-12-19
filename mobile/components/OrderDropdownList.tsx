import { useState, type ReactNode } from 'react'
import { ScrollView, StyleSheet, View } from 'react-native'

const TRACK_INSET = 6

export function OrderDropdownList({ label, maxHeight, children }: { label: string; maxHeight: number; children: ReactNode }) {
  const [viewportHeight, setViewportHeight] = useState(0)
  const [contentHeight, setContentHeight] = useState(0)
  const [scrollOffset, setScrollOffset] = useState(0)
  const scrollRange = contentHeight - viewportHeight
  const trackHeight = viewportHeight - 2 * TRACK_INSET
  const showScrollbar = trackHeight > 0 && scrollRange > 1
  const thumbHeight = showScrollbar ? Math.min(trackHeight, Math.max(18, trackHeight * viewportHeight / contentHeight)) : 0
  const thumbTop = showScrollbar ? (trackHeight - thumbHeight) * Math.min(1, Math.max(0, scrollOffset / scrollRange)) : 0

  return (
    <View>
      <ScrollView
        accessibilityLabel={label}
        nestedScrollEnabled
        keyboardShouldPersistTaps="handled"
        showsVerticalScrollIndicator={false}
        onLayout={event => setViewportHeight(event.nativeEvent.layout.height)}
        onContentSizeChange={(_, height) => setContentHeight(height)}
        onScroll={event => setScrollOffset(event.nativeEvent.contentOffset.y)}
        scrollEventThrottle={32}
        style={{ flexGrow: 0, maxHeight }}
        contentContainerStyle={[S.listContent, showScrollbar && S.listContentWithScrollbar]}
      >
        {children}
      </ScrollView>
      {showScrollbar && (
        <View pointerEvents="none" style={S.scrollTrack}>
          <View style={[S.scrollThumb, { height: thumbHeight, top: thumbTop }]} />
        </View>
      )}
    </View>
  )
}

const S = StyleSheet.create({
  listContent: { padding: 4 },
  listContentWithScrollbar: { paddingRight: 14 },
  scrollTrack: { position: 'absolute', top: TRACK_INSET, bottom: TRACK_INSET, right: 4, width: 4, borderRadius: 2, backgroundColor: '#E2E8F0' },
  scrollThumb: { position: 'absolute', width: '100%', borderRadius: 2, backgroundColor: '#64748B' },
})
