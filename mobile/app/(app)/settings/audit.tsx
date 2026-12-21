import { isAxiosError } from 'axios'
import { useSafeAreaInsets } from 'react-native-safe-area-context'
import {
  View,
  Text,
  ScrollView,
  TouchableOpacity,
  StyleSheet,
  ActivityIndicator,
  Alert,
  Modal,
  Platform,
} from 'react-native'
import { useCallback, useEffect, useRef, useState, type ComponentProps } from 'react'
import { Ionicons } from '@expo/vector-icons'
import { router } from 'expo-router'
import DateTimePicker from '@react-native-community/datetimepicker'
import { adminService, type AuditRange, type AuditStatus } from '../../../services/adminService'
import { apiClient } from '../../../services/apiClient'
import { formatDate, formatDateTime, datePickerToIST } from '../../../utils/date'

function formatBytes(bytes: number) {
  if (bytes === 0) return '0 B'
  if (bytes < 1024) return bytes + ' B'
  if (bytes < 1024 * 1024) return (bytes / 1024).toFixed(1) + ' KB'
  return (bytes / (1024 * 1024)).toFixed(2) + ' MB'
}

function toYMD(d: Date) {
  return datePickerToIST(d)
}

function StatusIndicator({ ok }: { ok: boolean }) {
  return <View style={[S.dot, { backgroundColor: ok ? '#10B981' : '#EF4444' }]} />
}

function InfoRow({ label, value }: { label: string; value: string }) {
  return (
    <View style={S.infoRow}>
      <Text style={S.infoLabel}>{label}</Text>
      <Text style={S.infoValue} numberOfLines={1}>{value}</Text>
    </View>
  )
}

function SectionCard({ title, children }: { title: string; children: React.ReactNode }) {
  return (
    <View style={S.card}>
      <Text style={S.cardTitle}>{title}</Text>
      {children}
    </View>
  )
}

function ExportActions({
  label, emailLabel = label, icon, primary = false, downloadDisabled, emailDisabled, downloading, sending, onDownload, onEmail,
}: {
  label: string
  emailLabel?: string
  icon: ComponentProps<typeof Ionicons>['name']
  primary?: boolean
  downloadDisabled: boolean
  emailDisabled: boolean
  downloading: boolean
  sending: boolean
  onDownload: () => void
  onEmail: () => void
}) {
  const downloadColor = downloadDisabled && !downloading ? '#9CA3AF' : primary ? '#FFF' : '#4F46E5'
  const emailColor = emailDisabled && !sending ? '#9CA3AF' : '#4F46E5'
  return (
    <View style={S.exportRow}>
      <TouchableOpacity
        accessibilityRole="button"
        accessibilityState={{ disabled: downloadDisabled, busy: downloading }}
        disabled={downloadDisabled}
        onPress={onDownload}
        style={[S.dlBtn, S.exportDownload, primary && S.dlBtnPrimary, downloadDisabled && !downloading && S.dlBtnDisabled]}
      >
        {downloading
          ? <ActivityIndicator size="small" color={downloadColor} />
          : <Ionicons name={icon} size={16} color={downloadColor} />}
        <Text style={[S.dlBtnText, S.exportLabel, { color: downloadColor }]}>
          {downloading ? 'Downloading…' : label}
        </Text>
      </TouchableOpacity>
      <TouchableOpacity
        accessibilityRole="button"
        accessibilityLabel={`Email CSV for ${emailLabel}`}
        accessibilityState={{ disabled: emailDisabled, busy: sending }}
        disabled={emailDisabled}
        onPress={onEmail}
        style={[S.emailBtn, emailDisabled && !sending && S.dlBtnDisabled]}
      >
        {sending
          ? <ActivityIndicator size="small" color={emailColor} />
          : <Ionicons name="mail-outline" size={18} color={emailColor} />}
      </TouchableOpacity>
    </View>
  )
}

// ─── Date Picker Sheet (iOS) ──────────────────────────────────────────────────
function DatePickerModal({
  visible,
  value,
  onCancel,
  onDone,
  insetBottom,
}: {
  visible: boolean
  value: Date
  onCancel: () => void
  onDone: (d: Date) => void
  insetBottom: number
}) {
  const [temp, setTemp] = useState(value)
  useEffect(() => { if (visible) setTemp(value) }, [visible, value])
  return (
    <Modal visible={visible} transparent animationType="slide" onRequestClose={onCancel}>
      <View style={{ flex: 1, justifyContent: 'flex-end', backgroundColor: 'rgba(0,0,0,0.3)' }}>
        <View style={{ backgroundColor: '#FFF', borderTopLeftRadius: 16, borderTopRightRadius: 16, paddingBottom: Math.max(insetBottom + 8, 24) }}>
          <View style={S.pickerHeader}>
            <TouchableOpacity onPress={onCancel}>
              <Text style={S.pickerCancel}>Cancel</Text>
            </TouchableOpacity>
            <TouchableOpacity onPress={() => onDone(temp)}>
              <Text style={S.pickerDone}>Done</Text>
            </TouchableOpacity>
          </View>
          <DateTimePicker
            value={temp}
            mode="date"
            display="spinner"
            onChange={(_, d) => { if (d) setTemp(d) }}
            style={{ width: '100%', height: 216 }}
          />
        </View>
      </View>
    </Modal>
  )
}

export default function AuditScreen() {
  const insets = useSafeAreaInsets()

  const [status, setStatus] = useState<AuditStatus | null>(null)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState(false)
  const [downloading, setDownloading] = useState<AuditRange | null>(null)
  const [sending, setSending] = useState<AuditRange | null>(null)
  const [emailResult, setEmailResult] = useState<{ ok: boolean; message: string } | null>(null)
  const emailInFlight = useRef(false)
  const [testing, setTesting] = useState(false)
  const [testResult, setTestResult] = useState<{ ok: boolean; message: string } | null>(null)

  // Custom date range stored as YYYY-MM-DD strings
  const [fromDate, setFromDate] = useState(toYMD(new Date()))
  const [toDate, setToDate] = useState(toYMD(new Date()))

  const exportAvailable = !!status?.csv_exists
  const dateRangeValid = fromDate <= toDate
  const exportDisabled = !exportAvailable || downloading !== null || sending !== null
  const emailDisabled = exportDisabled || !status?.email_configured

  // iOS picker state
  const [showFromPicker, setShowFromPicker] = useState(false)
  const [showToPicker, setShowToPicker] = useState(false)
  // Android inline picker state
  const [androidFromOpen, setAndroidFromOpen] = useState(false)
  const [androidToOpen, setAndroidToOpen] = useState(false)

  const fetchStatus = useCallback(async () => {
    setLoading(true)
    setError(false)
    try {
      const data = await adminService.getAuditStatus()
      setStatus(data)
    } catch {
      setError(true)
    } finally {
      setLoading(false)
    }
  }, [])

  useEffect(() => { fetchStatus() }, [fetchStatus])

  const handleTest = async () => {
    setTesting(true)
    setTestResult(null)
    try {
      const res = await adminService.testAuditWrite()
      setTestResult(res)
    } catch {
      setTestResult({ ok: false, message: 'R2 write test failed — check server logs.' })
    } finally {
      setTesting(false)
    }
  }

  const handleDownload = async (range: AuditRange) => {
    if (exportDisabled || emailInFlight.current || (range === 'custom' && !dateRangeValid)) return
    setDownloading(range)
    try {
      const params = { range, ...(range === 'custom' ? { from: fromDate, to: toDate } : {}) }
      const { data, headers } = await apiClient.get<string>('/admin/audit/download', {
        params,
        responseType: 'text',
      })
      const disposition = headers['content-disposition'] ?? ''
      const match = disposition.match(/filename="?([a-zA-Z0-9_-]+\.csv)"?/)
      const filename = match?.[1] ?? `orders_${range}_${toYMD(new Date())}.csv`
      if (Platform.OS === 'web') {
        const objectUrl = URL.createObjectURL(new Blob([data], { type: 'text/csv;charset=utf-8' }))
        const link = document.createElement('a')
        link.href = objectUrl
        link.download = filename
        link.click()
        URL.revokeObjectURL(objectUrl)
        return
      }

      const FileSystem = await import('expo-file-system/legacy')
      const Sharing = await import('expo-sharing')
      if (!FileSystem.cacheDirectory) throw new Error('Temporary storage is unavailable.')
      const canShare = await Sharing.isAvailableAsync()
      const dest = FileSystem.cacheDirectory + Date.now() + '_' + filename
      let keepFile = false
      try {
        await FileSystem.writeAsStringAsync(dest, data)
        if (canShare) {
          await Sharing.shareAsync(dest, { mimeType: 'text/csv', UTI: 'public.comma-separated-values-text' })
        } else {
          keepFile = true
          Alert.alert('Saved', `CSV saved to:\n${dest}`)
        }
      } finally {
        if (!keepFile) await FileSystem.deleteAsync(dest, { idempotent: true }).catch(() => undefined)
      }
    } catch (err) {
      const data = isAxiosError(err) ? err.response?.data : undefined
      let message = 'Could not download the audit CSV.'
      try {
        message = (typeof data === 'string' ? JSON.parse(data) : data)?.error ?? message
      } catch {
        // A non-JSON response has no server error message to show.
      }
      if (err instanceof Error && !isAxiosError(err)) message = err.message
      if (Platform.OS === 'web') alert(message)
      else Alert.alert('Download failed', message)
    } finally {
      setDownloading(null)
    }
  }

  const handleSendEmail = async (range: AuditRange) => {
    if (emailDisabled || emailInFlight.current || (range === 'custom' && !dateRangeValid)) return
    emailInFlight.current = true
    setSending(range)
    setEmailResult(null)
    try {
      setEmailResult(await adminService.sendAuditEmail(
        range === 'custom' ? { range, from_date: fromDate, to_date: toDate } : { range },
      ))
    } catch (err) {
      const message = isAxiosError<{ error?: string }>(err) ? err.response?.data?.error : undefined
      setEmailResult({ ok: false, message: message ?? 'Could not confirm that the audit email was sent.' })
    } finally {
      emailInFlight.current = false
      setSending(null)
    }
  }

  return (
    <View style={S.screen}>
      {/* Header */}
      <View style={[S.header, { paddingTop: insets.top + 16 }]}>
        <TouchableOpacity style={S.backBtn} onPress={() => router.navigate('/(app)/settings' as any)}>
          <Ionicons name="arrow-back" size={24} color="#111827" />
        </TouchableOpacity>
        <Text style={S.headerTitle}>Audit Log</Text>
        <TouchableOpacity style={S.refreshBtn} onPress={fetchStatus} disabled={loading}>
          <Ionicons name="refresh" size={20} color="#6B7280" />
        </TouchableOpacity>
      </View>

      {loading ? (
        <View style={S.center}>
          <ActivityIndicator size="large" color="#4F46E5" />
          <Text style={S.loadingText}>Loading status…</Text>
        </View>
      ) : error ? (
        <View style={S.center}>
          <Ionicons name="alert-circle-outline" size={44} color="#EF4444" />
          <Text style={S.errorText}>Failed to load audit status.</Text>
          <TouchableOpacity style={S.retryBtn} onPress={fetchStatus}>
            <Text style={S.retryText}>Retry</Text>
          </TouchableOpacity>
        </View>
      ) : status ? (
        <ScrollView
          contentContainerStyle={[S.scroll, { paddingBottom: Math.max(insets.bottom + 24, 40) }]}
          showsVerticalScrollIndicator={false}
        >
          {/* System Status */}
          <SectionCard title="SYSTEM STATUS">
            {([
              { label: 'R2 Storage', ok: status.storage_configured, detail: status.storage_configured ? 'Configured' : 'Not configured' },
              { label: 'Email Reports', ok: status.email_configured, detail: status.email_configured ? status.email_to : 'Not configured' },
              { label: 'CSV File', ok: status.csv_exists, detail: status.csv_exists ? 'Found on R2' : status.storage_error ?? 'Not created yet' },
            ]).map((row, i, arr) => (
              <View key={row.label}>
                <View style={S.statusRow}>
                  <StatusIndicator ok={row.ok} />
                  <View style={S.statusBody}>
                    <Text style={S.statusLabel}>{row.label}</Text>
                    <Text style={[S.statusDetail, { color: row.ok ? '#059669' : '#DC2626' }]}>
                      {row.detail}
                    </Text>
                  </View>
                </View>
                {i < arr.length - 1 && <View style={S.sep} />}
              </View>
            ))}
            {status.pending_exports != null && status.pending_exports > 0 && (
              <InfoRow label="Changes waiting for CSV export" value={status.pending_exports.toLocaleString()} />
            )}
          </SectionCard>

          {/* CSV Details */}
          {status.csv_exists && (
            <SectionCard title="CSV FILE">
              <InfoRow label="Orders logged" value={status.csv_row_count.toLocaleString()} />
              <View style={S.sep} />
              <InfoRow label="File size" value={formatBytes(status.csv_size_bytes)} />
              <View style={S.sep} />
              <InfoRow label="Last updated" value={status.csv_last_modified ? formatDateTime(status.csv_last_modified) : '—'} />
            </SectionCard>
          )}

          {/* Schedule */}
          <SectionCard title="REPORT SCHEDULE">
            <InfoRow label="Daily schedule" value={formatDateTime(status.next_daily_report)} />
            <View style={S.sep} />
            <InfoRow label="Monthly schedule" value={formatDateTime(status.next_monthly_report)} />
          </SectionCard>

          {/* Export */}
          <SectionCard title="MANUAL EXPORT">
            <Text style={{ color: '#6B7280', marginBottom: 12 }}>
              Date ranges use the order creation date. Email includes a summary and the CSV attachment.
            </Text>
            {!exportAvailable && (
              <View style={[S.alertBox, S.alertWarn]}>
                <Ionicons name="information-circle-outline" size={16} color="#92400E" />
                <Text style={[S.alertText, { color: '#92400E' }]}>
                  {status.storage_error ?? (status.storage_configured ? 'The orders CSV is not available yet.' : 'Configure R2 storage to enable the orders CSV.')}
                </Text>
              </View>
            )}

            <View style={S.exportList}>
              {([
                { range: 'all', label: 'All Orders', icon: 'download-outline', primary: true },
                { range: 'month', label: 'This Month', icon: 'calendar-outline', primary: false },
                { range: 'today', label: 'Today', icon: 'today-outline', primary: false },
              ] as const).map(({ range, label, icon, primary }) => (
                <ExportActions
                  key={range}
                  label={label}
                  icon={icon}
                  primary={primary}
                  downloadDisabled={exportDisabled}
                  emailDisabled={emailDisabled}
                  downloading={downloading === range}
                  sending={sending === range}
                  onDownload={() => handleDownload(range)}
                  onEmail={() => handleSendEmail(range)}
                />
              ))}
            </View>

            {/* Custom range */}
            <View style={S.customSection}>
              <Text style={S.customTitle}>Custom Range</Text>
              <View style={S.dateRow}>
                {/* From */}
                <View style={S.datePickerWrap}>
                  <Text style={S.datePickerLabel}>From</Text>
                  <TouchableOpacity
                    style={S.datePicker}
                    onPress={() => {
                      if (Platform.OS === 'ios') setShowFromPicker(true)
                      else setAndroidFromOpen(true)
                    }}
                  >
                    <Text style={S.datePickerText}>{formatDate(fromDate)}</Text>
                    <Ionicons name="calendar-outline" size={15} color="#6B7280" />
                  </TouchableOpacity>
                </View>
                {/* To */}
                <View style={S.datePickerWrap}>
                  <Text style={S.datePickerLabel}>To</Text>
                  <TouchableOpacity
                    style={S.datePicker}
                    onPress={() => {
                      if (Platform.OS === 'ios') setShowToPicker(true)
                      else setAndroidToOpen(true)
                    }}
                  >
                    <Text style={S.datePickerText}>{formatDate(toDate)}</Text>
                    <Ionicons name="calendar-outline" size={15} color="#6B7280" />
                  </TouchableOpacity>
                </View>
              </View>

              {/* Android inline pickers */}
              {Platform.OS === 'android' && androidFromOpen && (
                <DateTimePicker
                  value={new Date(fromDate + 'T00:00:00')}
                  mode="date"
                  display="default"
                  onChange={(event, d) => {
                    setAndroidFromOpen(false)
                    if (event.type === 'set' && d) setFromDate(toYMD(d))
                  }}
                />
              )}
              {Platform.OS === 'android' && androidToOpen && (
                <DateTimePicker
                  value={new Date(toDate + 'T00:00:00')}
                  mode="date"
                  display="default"
                  onChange={(event, d) => {
                    setAndroidToOpen(false)
                    if (event.type === 'set' && d) setToDate(toYMD(d))
                  }}
                />
              )}

              {!dateRangeValid && (
                <Text style={{ color: '#DC2626', marginBottom: 8 }}>The end date must be on or after the start date.</Text>
              )}
              <ExportActions
                label="Download Custom Range"
                emailLabel="Custom Range"
                icon="download-outline"
                downloadDisabled={exportDisabled || !dateRangeValid}
                emailDisabled={emailDisabled || !dateRangeValid}
                downloading={downloading === 'custom'}
                sending={sending === 'custom'}
                onDownload={() => handleDownload('custom')}
                onEmail={() => handleSendEmail('custom')}
              />
            </View>
            {emailResult && (
              <View style={[S.testResult, emailResult.ok ? S.testResultOk : S.testResultFail]}>
                <Ionicons name={emailResult.ok ? 'checkmark-circle' : 'close-circle'} size={16}
                  color={emailResult.ok ? '#059669' : '#DC2626'} />
                <Text accessibilityLiveRegion="polite" style={[S.testResultText, { color: emailResult.ok ? '#059669' : '#DC2626' }]}>
                  {emailResult.message}
                </Text>
              </View>
            )}
          </SectionCard>

          {/* Test R2 */}
          {status.storage_configured && (
            <SectionCard title="DIAGNOSTICS">
              <TouchableOpacity
                style={[S.dlBtn, testing && S.dlBtnDisabled]}
                onPress={handleTest}
                disabled={testing}
                activeOpacity={0.7}
              >
                {testing
                  ? <ActivityIndicator size="small" color="#4F46E5" />
                  : <Ionicons name="shield-checkmark-outline" size={16} color="#4F46E5" />
                }
                <Text style={[S.dlBtnText, testing && S.dlBtnTextDisabled]}>
                  {testing ? 'Testing…' : 'Test R2 Connection'}
                </Text>
              </TouchableOpacity>

              {testResult && (
                <View style={[S.testResult, testResult.ok ? S.testResultOk : S.testResultFail]}>
                  <Ionicons
                    name={testResult.ok ? 'checkmark-circle' : 'close-circle'}
                    size={16}
                    color={testResult.ok ? '#059669' : '#DC2626'}
                  />
                  <Text style={[S.testResultText, { color: testResult.ok ? '#059669' : '#DC2626' }]}>
                    {testResult.message}
                  </Text>
                </View>
              )}
            </SectionCard>
          )}
        </ScrollView>
      ) : null}

      {/* iOS date picker modals */}
      {Platform.OS === 'ios' && (
        <>
          <DatePickerModal
            visible={showFromPicker}
            value={new Date(fromDate + 'T00:00:00')}
            onCancel={() => setShowFromPicker(false)}
            onDone={(d) => { setFromDate(toYMD(d)); setShowFromPicker(false) }}
            insetBottom={insets.bottom}
          />
          <DatePickerModal
            visible={showToPicker}
            value={new Date(toDate + 'T00:00:00')}
            onCancel={() => setShowToPicker(false)}
            onDone={(d) => { setToDate(toYMD(d)); setShowToPicker(false) }}
            insetBottom={insets.bottom}
          />
        </>
      )}
    </View>
  )
}

const S = StyleSheet.create({
  screen: { flex: 1, backgroundColor: '#F5F6FA' },
  header: {
    flexDirection: 'row', alignItems: 'center',
    paddingHorizontal: 16, paddingBottom: 16,
    backgroundColor: '#FFFFFF',
    borderBottomWidth: StyleSheet.hairlineWidth, borderBottomColor: '#E5E7EB',
  },
  backBtn: { padding: 8, marginLeft: -8 },
  headerTitle: { flex: 1, fontSize: 20, fontWeight: '700', color: '#111827', marginLeft: 4 },
  refreshBtn: { padding: 8, marginRight: -8 },
  center: { flex: 1, alignItems: 'center', justifyContent: 'center', gap: 12 },
  loadingText: { fontSize: 14, color: '#9CA3AF' },
  errorText: { fontSize: 15, color: '#374151', fontWeight: '500' },
  retryBtn: { paddingHorizontal: 20, paddingVertical: 10, backgroundColor: '#EEF2FF', borderRadius: 8 },
  retryText: { fontSize: 14, fontWeight: '600', color: '#4F46E5' },
  scroll: { padding: 16, gap: 16 },
  card: {
    backgroundColor: '#FFFFFF', borderRadius: 16, padding: 16,
    shadowColor: '#000', shadowOpacity: 0.04, shadowRadius: 8,
    shadowOffset: { width: 0, height: 2 }, elevation: 2,
  },
  cardTitle: { fontSize: 11, fontWeight: '700', color: '#6B7280', letterSpacing: 0.6, marginBottom: 14 },
  statusRow: { flexDirection: 'row', alignItems: 'center', gap: 12, paddingVertical: 10 },
  dot: { width: 10, height: 10, borderRadius: 5, flexShrink: 0 },
  statusBody: { flex: 1 },
  statusLabel: { fontSize: 14, fontWeight: '600', color: '#111827' },
  statusDetail: { fontSize: 12, marginTop: 2 },
  sep: { height: StyleSheet.hairlineWidth, backgroundColor: '#F3F4F6' },
  infoRow: { flexDirection: 'row', justifyContent: 'space-between', alignItems: 'center', paddingVertical: 10 },
  infoLabel: { fontSize: 13, color: '#6B7280', fontWeight: '500' },
  infoValue: { fontSize: 13, fontWeight: '600', color: '#111827', maxWidth: '55%', textAlign: 'right' },
  alertBox: {
    flexDirection: 'row', alignItems: 'flex-start', gap: 8,
    backgroundColor: '#FEF2F2', borderRadius: 8, padding: 12, marginBottom: 14,
  },
  alertWarn: { backgroundColor: '#FFFBEB' },
  alertText: { flex: 1, fontSize: 13, color: '#DC2626', lineHeight: 18 },
  dlBtn: {
    flexDirection: 'row', alignItems: 'center', justifyContent: 'center', gap: 8,
    paddingVertical: 12, paddingHorizontal: 16, borderRadius: 10,
    borderWidth: 1, borderColor: '#E0E7FF', backgroundColor: '#EEF2FF',
  },
  dlBtnPrimary: { backgroundColor: '#6366F1', borderColor: '#6366F1' },
  dlBtnDisabled: { backgroundColor: '#F3F4F6', borderColor: '#E5E7EB' },
  dlBtnText: { fontSize: 14, fontWeight: '600', color: '#4F46E5' },
  dlBtnTextDisabled: { color: '#9CA3AF' },
  exportList: { gap: 10, marginBottom: 10 },
  exportRow: { flexDirection: 'row', gap: 8 },
  exportDownload: { flex: 1, minHeight: 44 },
  exportLabel: { flexShrink: 1, textAlign: 'center' },
  emailBtn: {
    width: 46, minHeight: 44, alignItems: 'center', justifyContent: 'center',
    borderWidth: 1, borderColor: '#E0E7FF', borderRadius: 10, backgroundColor: '#FFFFFF',
  },
  customSection: { marginTop: 8, paddingTop: 14, borderTopWidth: StyleSheet.hairlineWidth, borderTopColor: '#F3F4F6', gap: 10 },
  customTitle: { fontSize: 12, fontWeight: '600', color: '#6B7280' },
  dateRow: { flexDirection: 'row', gap: 10 },
  datePickerWrap: { flex: 1, gap: 4 },
  datePickerLabel: { fontSize: 12, fontWeight: '600', color: '#6B7280' },
  datePicker: {
    flexDirection: 'row', alignItems: 'center', justifyContent: 'space-between',
    paddingVertical: 10, paddingHorizontal: 12, borderRadius: 8,
    borderWidth: 1, borderColor: '#D1D5DB', backgroundColor: '#F9FAFB',
  },
  datePickerText: { fontSize: 13, fontWeight: '600', color: '#374151' },
  testResult: { flexDirection: 'row', alignItems: 'center', gap: 8, marginTop: 10, padding: 10, borderRadius: 8 },
  testResultOk: { backgroundColor: '#ECFDF5' },
  testResultFail: { backgroundColor: '#FEF2F2' },
  testResultText: { flex: 1, fontSize: 13, fontWeight: '600', lineHeight: 18 },
  pickerHeader: {
    flexDirection: 'row', justifyContent: 'space-between', alignItems: 'center',
    paddingHorizontal: 16, paddingVertical: 12,
    borderBottomWidth: 1, borderBottomColor: '#F1F5F9',
  },
  pickerCancel: { fontSize: 16, color: '#6B7280', fontWeight: '600' },
  pickerDone: { fontSize: 16, color: '#6366F1', fontWeight: '700' },
})
