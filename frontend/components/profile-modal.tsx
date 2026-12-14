"use client"

import React, { useState, useEffect, useRef } from "react"
import { useAuthStore } from "@/store/useAuthStore"
import { api } from "@/lib/api"
import { toast } from "sonner"
import { 
  Camera, 
  Trash2, 
  Phone, 
  MessageCircle, 
  ShieldAlert, 
  GraduationCap, 
  BookOpenCheck, 
  KeyRound, 
  User as UserIcon, 
  X, 
  Loader2, 
  Check, 
  Lock, 
  Users, 
  School,
  Crown
} from "lucide-react"
import { User, ProjectGroup } from "@/types"

interface ProfileModalProps {
  isOpen: boolean
  onClose: () => void
}

export function ProfileModal({ isOpen, onClose }: ProfileModalProps) {
  const { user, setUser, refreshProfile } = useAuthStore()
  const [activeTab, setActiveTab] = useState<"contact" | "academic" | "security">("contact")

  // Profile Form State initialized directly from user
  const [fullName, setFullName] = useState(user?.full_name || "")
  const [phoneNumber, setPhoneNumber] = useState(user?.phone_number || "")
  const [lineId, setLineId] = useState(user?.line_id || "")
  const [isSavingProfile, setIsSavingProfile] = useState(false)

  // Avatar Upload State
  const [isUploadingAvatar, setIsUploadingAvatar] = useState(false)
  const fileInputRef = useRef<HTMLInputElement>(null)

  // Academic / Group Info State
  const [groupInfo, setGroupInfo] = useState<ProjectGroup | null>(null)
  const [isLeader, setIsLeader] = useState<boolean>(false)
  const [isLoadingGroup, setIsLoadingGroup] = useState(false)

  // Change Password State
  const [oldPassword, setOldPassword] = useState("")
  const [newPassword, setNewPassword] = useState("")
  const [confirmPassword, setConfirmPassword] = useState("")
  const [isChangingPass, setIsChangingPass] = useState(false)

  // Initialize and refresh data when modal opens
  useEffect(() => {
    if (!isOpen) return

    setIsLoadingGroup(true)
    api.get<{ success?: boolean; data?: { user?: User; group_info?: ProjectGroup; is_leader?: boolean } }>("/auth/me")
      .then((res) => {
        if (res?.data?.user) {
          setUser(res.data.user)
          setFullName(res.data.user.full_name || "")
          setPhoneNumber(res.data.user.phone_number || "")
          setLineId(res.data.user.line_id || "")
        }
        if (res?.data?.group_info) {
          setGroupInfo(res.data.group_info)
        } else {
          setGroupInfo(null)
        }
        if (typeof res?.data?.is_leader === "boolean") {
          setIsLeader(res.data.is_leader)
        }
      })
      .catch(() => {})
      .finally(() => setIsLoadingGroup(false))
  }, [isOpen, setUser])

  if (!isOpen || !user) return null

  const isStudent = user.role === "STUDENT"

  const getRoleBadge = () => {
    switch (user.role) {
      case "ADMIN":
        return (
          <span className="inline-flex items-center gap-1.5 bg-brand-100 dark:bg-brand-900/60 text-brand-700 dark:text-brand-300 text-xs font-bold px-2.5 py-1 rounded-xl">
            <ShieldAlert className="w-3.5 h-3.5" /> ผู้ดูแลระบบ
          </span>
        )
      case "TEACHER":
        return (
          <span className="inline-flex items-center gap-1.5 bg-blue-100 dark:bg-blue-950 text-blue-700 dark:text-blue-300 text-xs font-bold px-2.5 py-1 rounded-xl">
            <BookOpenCheck className="w-3.5 h-3.5" /> ครูผู้สอน
          </span>
        )
      default:
        return (
          <span className="inline-flex items-center gap-1.5 bg-emerald-100 dark:bg-emerald-950 text-emerald-700 dark:text-emerald-300 text-xs font-bold px-2.5 py-1 rounded-xl">
            <GraduationCap className="w-3.5 h-3.5" /> นักเรียน {user.room ? `ม.${user.room}` : ""}
          </span>
        )
    }
  }

  // Handle Avatar Selection & Upload
  const handleAvatarFileChange = async (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0]
    if (!file) return

    if (file.size > 5 * 1024 * 1024) {
      toast.error("ขนาดไฟล์รูปภาพต้องไม่เกิน 5MB")
      return
    }

    const validTypes = ["image/jpeg", "image/png", "image/webp", "image/jpg"]
    if (!validTypes.includes(file.type)) {
      toast.error("รองรับเฉพาะไฟล์รูปภาพ JPG, PNG, WEBP เท่านั้น")
      return
    }

    const formData = new FormData()
    formData.append("avatar", file)

    setIsUploadingAvatar(true)
    try {
      const res = await api.uploadFormData<{ success?: boolean; avatar_path?: string; message?: string; data?: User }>("/auth/avatar", formData)
      toast.success(res?.message || "อัปโหลดรูปโปรไฟล์สำเร็จ")
      if (res?.data) {
        setUser(res.data)
      } else {
        await refreshProfile()
      }
      // Dispatch custom event so navbar and other components refresh
      if (typeof window !== "undefined") {
        window.dispatchEvent(new Event("profile-updated"))
      }
    } catch (err: unknown) {
      const msg = err instanceof Error ? err.message : "อัปโหลดรูปภาพไม่สำเร็จ"
      toast.error(msg)
    } finally {
      setIsUploadingAvatar(false)
      if (fileInputRef.current) {
        fileInputRef.current.value = ""
      }
    }
  }

  // Handle Remove Avatar
  const handleDeleteAvatar = async () => {
    if (!user.avatar_path) return

    if (!confirm("คุณต้องการลบรูปภาพโปรไฟล์นี้ใช่หรือไม่?")) return

    setIsUploadingAvatar(true)
    try {
      const res = await api.delete<{ success?: boolean; message?: string; data?: User }>("/auth/avatar")
      toast.success(res?.message || "ลบรูปโปรไฟล์เรียบร้อยแล้ว")
      if (res?.data) {
        setUser(res.data)
      } else {
        await refreshProfile()
      }
      if (typeof window !== "undefined") {
        window.dispatchEvent(new Event("profile-updated"))
      }
    } catch (err: unknown) {
      const msg = err instanceof Error ? err.message : "ลบรูปภาพไม่สำเร็จ"
      toast.error(msg)
    } finally {
      setIsUploadingAvatar(false)
    }
  }

  // Handle Profile Save
  const handleSaveProfile = async (e: React.FormEvent) => {
    e.preventDefault()
    setIsSavingProfile(true)

    try {
      const payload: { full_name?: string; phone_number: string; line_id: string } = {
        phone_number: phoneNumber.trim(),
        line_id: lineId.trim(),
      }

      if (!isStudent && fullName.trim()) {
        payload.full_name = fullName.trim()
      }

      const res = await api.put<{ success?: boolean; message?: string; data?: User }>("/auth/profile", payload)
      toast.success(res?.message || "บันทึกข้อมูลโปรไฟล์สำเร็จ")
      if (res?.data) {
        setUser(res.data)
      } else {
        await refreshProfile()
      }
      if (typeof window !== "undefined") {
        window.dispatchEvent(new Event("profile-updated"))
      }
    } catch (err: unknown) {
      const msg = err instanceof Error ? err.message : "บันทึกข้อมูลไม่สำเร็จ"
      toast.error(msg)
    } finally {
      setIsSavingProfile(false)
    }
  }

  // Handle Change Password
  const handleChangePassword = async (e: React.FormEvent) => {
    e.preventDefault()

    if (newPassword.length < 6) {
      toast.error("รหัสผ่านใหม่ต้องมีความยาวอย่างน้อย 6 ตัวอักษร")
      return
    }
    if (newPassword !== confirmPassword) {
      toast.error("รหัสผ่านใหม่และการยืนยันรหัสผ่านไม่ตรงกัน")
      return
    }

    setIsChangingPass(true)
    try {
      await api.post("/auth/change-password", {
        old_password: oldPassword,
        new_password: newPassword,
      })
      toast.success("เปลี่ยนรหัสผ่านสำเร็จเรียบร้อยแล้ว")
      setOldPassword("")
      setNewPassword("")
      setConfirmPassword("")
      setActiveTab("contact")
    } catch (err: unknown) {
      const msg = err instanceof Error ? err.message : "เปลี่ยนรหัสผ่านไม่สำเร็จ"
      toast.error(msg)
    } finally {
      setIsChangingPass(false)
    }
  }

  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center p-4 bg-black/60 backdrop-blur-xs animate-in fade-in duration-150"
      onClick={onClose}
      role="dialog"
      aria-modal="true"
    >
      <div
        className="bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 rounded-3xl p-6 sm:p-8 w-full max-w-2xl shadow-2xl space-y-6 max-h-[90vh] overflow-y-auto animate-in zoom-in-95 duration-150"
        onClick={(e) => e.stopPropagation()}
      >
        {/* Header with Close Button */}
        <div className="flex items-start justify-between">
          <div className="flex items-center gap-4">
            {/* Avatar Box */}
            <div className="relative group shrink-0">
              <div className="w-20 h-20 sm:w-24 sm:h-24 rounded-2xl overflow-hidden bg-gradient-to-br from-brand-100 to-brand-200 dark:from-brand-950 dark:to-slate-900 border-2 border-brand-200 dark:border-brand-800 shadow-md flex items-center justify-center">
                {user.avatar_path ? (
                  // eslint-disable-next-line @next/next/no-img-element
                  <img
                    src={api.getFileUrl(user.avatar_path)}
                    alt={user.full_name}
                    className="w-full h-full object-cover"
                  />
                ) : (
                  <div className="flex flex-col items-center justify-center text-brand-600 dark:text-brand-300 font-bold text-2xl">
                    {user.full_name ? user.full_name.charAt(0) : <UserIcon className="w-8 h-8" />}
                  </div>
                )}

                {isUploadingAvatar && (
                  <div className="absolute inset-0 bg-black/50 flex items-center justify-center text-white">
                    <Loader2 className="w-6 h-6 animate-spin" />
                  </div>
                )}
              </div>

              {/* Upload Trigger Button */}
              <button
                type="button"
                onClick={() => fileInputRef.current?.click()}
                disabled={isUploadingAvatar}
                className="absolute -bottom-2 -right-2 p-2 rounded-xl bg-brand-500 hover:bg-brand-600 text-white shadow-lg transition-transform hover:scale-105 cursor-pointer disabled:opacity-50"
                title="เปลี่ยนรูปโปรไฟล์"
              >
                <Camera className="w-4 h-4" />
              </button>

              <input
                ref={fileInputRef}
                type="file"
                accept="image/png,image/jpeg,image/webp,image/jpg"
                className="hidden"
                onChange={handleAvatarFileChange}
              />
            </div>

            {/* User Title & Badges */}
            <div className="space-y-1">
              <div className="flex flex-wrap items-center gap-2">
                <h3 className="text-lg sm:text-xl font-bold text-slate-900 dark:text-white">
                  {user.full_name}
                </h3>
                {getRoleBadge()}
              </div>

              <p className="text-xs text-slate-500 dark:text-slate-400 font-en">
                {user.student_id ? `รหัสนักเรียน: ${user.student_id}` : user.email}
              </p>

              <div className="flex items-center gap-2 text-[11px] text-slate-500 dark:text-slate-400 pt-0.5">
                {user.room && (
                  <span className="px-2 py-0.5 rounded-md bg-slate-100 dark:bg-slate-800 text-slate-700 dark:text-slate-300 font-semibold">
                    ห้อง {user.room}
                  </span>
                )}
                {user.academic_year && (
                  <span className="px-2 py-0.5 rounded-md bg-slate-100 dark:bg-slate-800 text-slate-700 dark:text-slate-300 font-en">
                    ปีการศึกษา {user.academic_year}
                  </span>
                )}
                {user.avatar_path && (
                  <button
                    type="button"
                    onClick={handleDeleteAvatar}
                    className="text-red-500 hover:text-red-600 text-[10px] flex items-center gap-1 hover:underline cursor-pointer ml-1"
                    title="ลบรูปโปรไฟล์"
                  >
                    <Trash2 className="w-3 h-3" /> ลบรูป
                  </button>
                )}
              </div>
            </div>
          </div>

          <button
            type="button"
            onClick={onClose}
            className="text-slate-400 hover:text-slate-600 dark:hover:text-slate-200 p-1.5 rounded-xl hover:bg-slate-100 dark:hover:bg-slate-800 transition-colors cursor-pointer"
            title="ปิด (ESC)"
          >
            <X className="w-5 h-5" />
          </button>
        </div>

        {/* Tab Navigation */}
        <div className="flex border-b border-slate-200 dark:border-slate-800">
          <button
            type="button"
            onClick={() => setActiveTab("contact")}
            className={`flex items-center gap-2 px-4 py-2.5 text-xs font-semibold border-b-2 transition-colors cursor-pointer ${
              activeTab === "contact"
                ? "border-brand-500 text-brand-600 dark:text-brand-400"
                : "border-transparent text-slate-500 hover:text-slate-700 dark:text-slate-400 dark:hover:text-slate-200"
            }`}
          >
            <UserIcon className="w-4 h-4" />
            ข้อมูลส่วนตัว & ติดต่อ
          </button>

          <button
            type="button"
            onClick={() => setActiveTab("academic")}
            className={`flex items-center gap-2 px-4 py-2.5 text-xs font-semibold border-b-2 transition-colors cursor-pointer ${
              activeTab === "academic"
                ? "border-brand-500 text-brand-600 dark:text-brand-400"
                : "border-transparent text-slate-500 hover:text-slate-700 dark:text-slate-400 dark:hover:text-slate-200"
            }`}
          >
            {isStudent ? <Users className="w-4 h-4" /> : <School className="w-4 h-4" />}
            {isStudent ? "กลุ่มโครงงาน & สมาชิก" : "ห้องเรียน & สิทธิ์การสอน"}
          </button>

          <button
            type="button"
            onClick={() => setActiveTab("security")}
            className={`flex items-center gap-2 px-4 py-2.5 text-xs font-semibold border-b-2 transition-colors cursor-pointer ${
              activeTab === "security"
                ? "border-brand-500 text-brand-600 dark:text-brand-400"
                : "border-transparent text-slate-500 hover:text-slate-700 dark:text-slate-400 dark:hover:text-slate-200"
            }`}
          >
            <KeyRound className="w-4 h-4" />
            ความปลอดภัย & รหัสผ่าน
          </button>
        </div>

        {/* Tab Content: 1. Contact & Personal Info */}
        {activeTab === "contact" && (
          <form onSubmit={handleSaveProfile} className="space-y-4">
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
              {/* Full Name */}
              <div className="space-y-1 sm:col-span-2">
                <div className="flex items-center justify-between">
                  <label className="text-xs font-semibold text-slate-700 dark:text-slate-300">
                    ชื่อ-นามสกุล
                  </label>
                  {isStudent && (
                    <span className="text-[11px] text-amber-600 dark:text-amber-400 flex items-center gap-1">
                      <Lock className="w-3 h-3" /> ล็อกโดยระบบ (ติดต่อครู/แอดมินเพื่อแก้ไข)
                    </span>
                  )}
                </div>
                <input
                  type="text"
                  value={fullName}
                  onChange={(e) => setFullName(e.target.value)}
                  disabled={isStudent}
                  className={`w-full px-4 py-2.5 rounded-xl border text-xs outline-none transition-colors ${
                    isStudent
                      ? "bg-slate-100 dark:bg-slate-800/60 border-slate-200 dark:border-slate-800 text-slate-500 dark:text-slate-400 cursor-not-allowed"
                      : "bg-slate-50 dark:bg-slate-950 border-slate-200 dark:border-slate-800 text-slate-900 dark:text-white focus:border-brand-500 focus:ring-2 focus:ring-brand-500/20"
                  }`}
                  placeholder="กรอกชื่อ-นามสกุล"
                  required
                />
              </div>

              {/* Student ID (Students only) */}
              {isStudent && (
                <div className="space-y-1">
                  <label className="text-xs font-semibold text-slate-700 dark:text-slate-300 flex items-center gap-1">
                    รหัสนักเรียน <Lock className="w-3 h-3 text-slate-400" />
                  </label>
                  <input
                    type="text"
                    value={user.student_id || "-"}
                    disabled
                    className="w-full px-4 py-2.5 rounded-xl bg-slate-100 dark:bg-slate-800/60 border border-slate-200 dark:border-slate-800 text-slate-500 dark:text-slate-400 text-xs cursor-not-allowed font-en"
                  />
                </div>
              )}

              {/* Room (Students only) */}
              {isStudent && (
                <div className="space-y-1">
                  <label className="text-xs font-semibold text-slate-700 dark:text-slate-300 flex items-center gap-1">
                    ห้องเรียน <Lock className="w-3 h-3 text-slate-400" />
                  </label>
                  <input
                    type="text"
                    value={user.room ? `ม.${user.room}` : "-"}
                    disabled
                    className="w-full px-4 py-2.5 rounded-xl bg-slate-100 dark:bg-slate-800/60 border border-slate-200 dark:border-slate-800 text-slate-500 dark:text-slate-400 text-xs cursor-not-allowed"
                  />
                </div>
              )}

              {/* Email */}
              <div className={`space-y-1 ${!isStudent ? "sm:col-span-2" : ""}`}>
                <label className="text-xs font-semibold text-slate-700 dark:text-slate-300 flex items-center gap-1">
                  อีเมล (เข้าสู่ระบบ) <Lock className="w-3 h-3 text-slate-400" />
                </label>
                <input
                  type="email"
                  value={user.email}
                  disabled
                  className="w-full px-4 py-2.5 rounded-xl bg-slate-100 dark:bg-slate-800/60 border border-slate-200 dark:border-slate-800 text-slate-500 dark:text-slate-400 text-xs cursor-not-allowed font-en"
                />
              </div>

              {/* Academic Year */}
              {user.academic_year && isStudent && (
                <div className="space-y-1 sm:col-span-2">
                  <label className="text-xs font-semibold text-slate-700 dark:text-slate-300 flex items-center gap-1">
                    ปีการศึกษา <Lock className="w-3 h-3 text-slate-400" />
                  </label>
                  <input
                    type="text"
                    value={user.academic_year}
                    disabled
                    className="w-full px-4 py-2.5 rounded-xl bg-slate-100 dark:bg-slate-800/60 border border-slate-200 dark:border-slate-800 text-slate-500 dark:text-slate-400 text-xs cursor-not-allowed font-en"
                  />
                </div>
              )}

              {/* Phone Number */}
              <div className="space-y-1">
                <label className="text-xs font-semibold text-slate-700 dark:text-slate-300 flex items-center gap-1.5">
                  <Phone className="w-3.5 h-3.5 text-brand-500" /> เบอร์โทรศัพท์สำหรับติดต่อ
                </label>
                <input
                  type="tel"
                  value={phoneNumber}
                  onChange={(e) => setPhoneNumber(e.target.value)}
                  className="w-full px-4 py-2.5 rounded-xl bg-slate-50 dark:bg-slate-950 border border-slate-200 dark:border-slate-800 text-slate-900 dark:text-white text-xs outline-none focus:border-brand-500 focus:ring-2 focus:ring-brand-500/20 font-en"
                  placeholder="เช่น 0812345678"
                />
                <p className="text-[10px] text-slate-500 dark:text-slate-400">
                  สำหรับให้ครูที่ปรึกษาหรือสมาชิกติดต่อกรณีเร่งด่วน
                </p>
              </div>

              {/* Line ID */}
              <div className="space-y-1">
                <label className="text-xs font-semibold text-slate-700 dark:text-slate-300 flex items-center gap-1.5">
                  <MessageCircle className="w-3.5 h-3.5 text-emerald-500" /> Line ID
                </label>
                <input
                  type="text"
                  value={lineId}
                  onChange={(e) => setLineId(e.target.value)}
                  className="w-full px-4 py-2.5 rounded-xl bg-slate-50 dark:bg-slate-950 border border-slate-200 dark:border-slate-800 text-slate-900 dark:text-white text-xs outline-none focus:border-brand-500 focus:ring-2 focus:ring-brand-500/20 font-en"
                  placeholder="เช่น somchai_tu"
                />
                <p className="text-[10px] text-slate-500 dark:text-slate-400">
                  สำหรับประสานงานโครงงานทาง Line
                </p>
              </div>
            </div>

            <div className="flex justify-end gap-3 pt-3 border-t border-slate-200 dark:border-slate-800">
              <button
                type="button"
                onClick={onClose}
                className="px-4 py-2.5 rounded-xl bg-slate-100 hover:bg-slate-200 dark:bg-slate-800 dark:hover:bg-slate-700 text-slate-700 dark:text-slate-300 text-xs font-semibold transition-colors cursor-pointer"
              >
                ปิด
              </button>
              <button
                type="submit"
                disabled={isSavingProfile}
                className="px-5 py-2.5 rounded-xl bg-brand-500 hover:bg-brand-600 text-white text-xs font-semibold shadow-md shadow-brand-500/20 transition-colors disabled:opacity-50 cursor-pointer flex items-center gap-2"
              >
                {isSavingProfile ? (
                  <>
                    <Loader2 className="w-3.5 h-3.5 animate-spin" />
                    กำลังบันทึก...
                  </>
                ) : (
                  <>
                    <Check className="w-3.5 h-3.5" />
                    บันทึกข้อมูล
                  </>
                )}
              </button>
            </div>
          </form>
        )}

        {/* Tab Content: 2. Academic / CPMS Context */}
        {activeTab === "academic" && (
          <div className="space-y-4">
            {isStudent ? (
              // Student Project Info
              <div className="space-y-4">
                {isLoadingGroup ? (
                  <div className="p-8 flex items-center justify-center text-slate-500">
                    <Loader2 className="w-6 h-6 animate-spin text-brand-500" />
                  </div>
                ) : groupInfo ? (
                  <div className="p-4 sm:p-5 rounded-2xl bg-slate-50 dark:bg-slate-950/60 border border-slate-200/80 dark:border-slate-800 space-y-4">
                    <div className="flex items-start justify-between">
                      <div>
                        <div className="flex items-center gap-2">
                          <span className="text-[10px] font-bold px-2 py-0.5 rounded-md bg-brand-100 dark:bg-brand-950 text-brand-700 dark:text-brand-300">
                            โครงงานประจำปี {groupInfo.academic_year}
                          </span>
                          {isLeader && (
                            <span className="text-[10px] font-bold px-2 py-0.5 rounded-md bg-amber-100 dark:bg-amber-950 text-amber-700 dark:text-amber-300 flex items-center gap-1">
                              <Crown className="w-3 h-3" /> คุณเป็นหัวหน้ากลุ่ม
                            </span>
                          )}
                        </div>
                        <h4 className="text-sm sm:text-base font-bold text-slate-900 dark:text-white mt-1.5">
                          {groupInfo.project_name_th}
                        </h4>
                        <p className="text-xs text-slate-500 dark:text-slate-400 font-en">
                          {groupInfo.project_name_en}
                        </p>
                      </div>
                    </div>

                    <div className="grid grid-cols-1 sm:grid-cols-2 gap-3 pt-2 border-t border-slate-200 dark:border-slate-800 text-xs">
                      <div>
                        <span className="text-slate-500 dark:text-slate-400 block text-[11px]">ครูที่ปรึกษาโครงงาน:</span>
                        <span className="font-semibold text-slate-800 dark:text-slate-200">
                          {groupInfo.advisor?.full_name || groupInfo.advisor_name || "ยังไม่ได้เลือกครูที่ปรึกษา"}
                        </span>
                      </div>
                      <div>
                        <span className="text-slate-500 dark:text-slate-400 block text-[11px]">ห้องเรียนกลุ่ม:</span>
                        <span className="font-semibold text-slate-800 dark:text-slate-200">
                          {groupInfo.room ? `ม.${groupInfo.room}` : "-"}
                        </span>
                      </div>
                    </div>

                    {/* Members List */}
                    {groupInfo.members && groupInfo.members.length > 0 && (
                      <div className="pt-2 border-t border-slate-200 dark:border-slate-800 space-y-2">
                        <span className="text-xs font-semibold text-slate-700 dark:text-slate-300 block">
                          สมาชิกในกลุ่ม ({groupInfo.members.length} คน):
                        </span>
                        <div className="space-y-1.5">
                          {groupInfo.members.map((m) => (
                            <div
                              key={m.id}
                              className="flex items-center justify-between p-2 rounded-xl bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 text-xs"
                            >
                              <div className="flex items-center gap-2">
                                <div className="w-6 h-6 rounded-full overflow-hidden bg-brand-100 dark:bg-brand-950 flex items-center justify-center text-[10px] font-bold text-brand-600">
                                  {m.user?.avatar_path ? (
                                    // eslint-disable-next-line @next/next/no-img-element
                                    <img src={api.getFileUrl(m.user.avatar_path)} alt="" className="w-full h-full object-cover" />
                                  ) : (
                                    m.user?.full_name?.charAt(0) || "U"
                                  )}
                                </div>
                                <span className="font-medium text-slate-800 dark:text-slate-200">
                                  {m.user?.full_name}
                                </span>
                                {m.is_leader && (
                                  <span className="text-[10px] font-bold text-amber-600 dark:text-amber-400 flex items-center gap-0.5">
                                    <Crown className="w-3 h-3" /> หัวหน้า
                                  </span>
                                )}
                              </div>
                              <span className="text-[11px] text-slate-500 font-en">
                                {m.user?.student_id || m.user?.room ? `ม.${m.user?.room}` : ""}
                              </span>
                            </div>
                          ))}
                        </div>
                      </div>
                    )}
                  </div>
                ) : (
                  <div className="p-6 text-center rounded-2xl bg-slate-50 dark:bg-slate-950/60 border border-slate-200 dark:border-slate-800 text-slate-500 space-y-2">
                    <Users className="w-8 h-8 mx-auto text-slate-400" />
                    <p className="text-xs">คุณยังไม่ได้เข้าร่วมหรือสร้างกลุ่มโครงงาน</p>
                  </div>
                )}
              </div>
            ) : user.role === "TEACHER" ? (
              // Teacher Assigned Rooms
              <div className="space-y-4">
                <div className="p-4 sm:p-5 rounded-2xl bg-slate-50 dark:bg-slate-950/60 border border-slate-200 dark:border-slate-800 space-y-3">
                  <h4 className="text-xs font-bold text-slate-700 dark:text-slate-300 flex items-center gap-2">
                    <School className="w-4 h-4 text-blue-500" />
                    ห้องเรียนที่ได้รับมอบหมายดูแล
                  </h4>

                  {user.teacher_assignments && user.teacher_assignments.length > 0 ? (
                    <div className="flex flex-wrap gap-2">
                      {user.teacher_assignments.map((ta) => (
                        <div
                          key={ta.id}
                          className="px-3 py-1.5 rounded-xl bg-blue-50 dark:bg-blue-950 border border-blue-200 dark:border-blue-900 text-blue-700 dark:text-blue-300 text-xs font-semibold flex items-center gap-1.5"
                        >
                          <span className="w-2 h-2 rounded-full bg-blue-500"></span>
                          มัธยมศึกษาปีที่ {ta.room} (ปี {ta.academic_year})
                        </div>
                      ))}
                    </div>
                  ) : (
                    <p className="text-xs text-slate-500">
                      ยังไม่มีห้องเรียนที่ได้รับมอบหมายในระบบ (ติดต่อแอดมินเพื่อกำหนดห้องเรียน)
                    </p>
                  )}
                </div>
              </div>
            ) : (
              // Admin Privilege Summary
              <div className="p-5 rounded-2xl bg-slate-50 dark:bg-slate-950/60 border border-slate-200 dark:border-slate-800 space-y-3">
                <div className="flex items-center gap-2.5">
                  <div className="w-9 h-9 rounded-xl bg-brand-100 dark:bg-brand-950 flex items-center justify-center text-brand-600">
                    <ShieldAlert className="w-5 h-5" />
                  </div>
                  <div>
                    <h4 className="text-sm font-bold text-slate-900 dark:text-white">
                      สิทธิ์ผู้ดูแลระบบสูงสุด (Super Administrator)
                    </h4>
                    <p className="text-xs text-slate-500">
                      สามารถบริหารจัดการโครงสร้างผู้ใช้ ปีการศึกษา เกณฑ์ประเมิน และการตั้งค่าระบบได้ครบทุกโมดูล
                    </p>
                  </div>
                </div>
              </div>
            )}
          </div>
        )}

        {/* Tab Content: 3. Security & Password */}
        {activeTab === "security" && (
          <form onSubmit={handleChangePassword} className="space-y-4">
            <div className="space-y-1.5">
              <label className="text-xs font-semibold text-slate-700 dark:text-slate-300">
                รหัสผ่านปัจจุบัน
              </label>
              <input
                type="password"
                required
                value={oldPassword}
                onChange={(e) => setOldPassword(e.target.value)}
                className="w-full px-4 py-2.5 rounded-xl bg-slate-50 dark:bg-slate-950 border border-slate-200 dark:border-slate-800 text-slate-900 dark:text-white text-xs outline-none focus:border-brand-500 focus:ring-2 focus:ring-brand-500/20"
                placeholder="กรอกรหัสผ่านเดิมเพื่อยืนยันตัวตน"
              />
            </div>

            <div className="space-y-1.5">
              <label className="text-xs font-semibold text-slate-700 dark:text-slate-300">
                รหัสผ่านใหม่ (อย่างน้อย 6 ตัวอักษร)
              </label>
              <input
                type="password"
                required
                value={newPassword}
                onChange={(e) => setNewPassword(e.target.value)}
                className="w-full px-4 py-2.5 rounded-xl bg-slate-50 dark:bg-slate-950 border border-slate-200 dark:border-slate-800 text-slate-900 dark:text-white text-xs outline-none focus:border-brand-500 focus:ring-2 focus:ring-brand-500/20"
                placeholder="กรอกรหัสผ่านใหม่"
              />
            </div>

            <div className="space-y-1.5">
              <label className="text-xs font-semibold text-slate-700 dark:text-slate-300">
                ยืนยันรหัสผ่านใหม่
              </label>
              <input
                type="password"
                required
                value={confirmPassword}
                onChange={(e) => setConfirmPassword(e.target.value)}
                className="w-full px-4 py-2.5 rounded-xl bg-slate-50 dark:bg-slate-950 border border-slate-200 dark:border-slate-800 text-slate-900 dark:text-white text-xs outline-none focus:border-brand-500 focus:ring-2 focus:ring-brand-500/20"
                placeholder="กรอกรหัสผ่านใหม่อีกครั้ง"
              />
            </div>

            <div className="flex justify-end gap-3 pt-3 border-t border-slate-200 dark:border-slate-800">
              <button
                type="button"
                onClick={() => {
                  setOldPassword("")
                  setNewPassword("")
                  setConfirmPassword("")
                  setActiveTab("contact")
                }}
                className="px-4 py-2.5 rounded-xl bg-slate-100 hover:bg-slate-200 dark:bg-slate-800 dark:hover:bg-slate-700 text-slate-700 dark:text-slate-300 text-xs font-semibold transition-colors cursor-pointer"
              >
                ยกเลิก
              </button>
              <button
                type="submit"
                disabled={isChangingPass}
                className="px-5 py-2.5 rounded-xl bg-brand-500 hover:bg-brand-600 text-white text-xs font-semibold shadow-md shadow-brand-500/20 transition-colors disabled:opacity-50 cursor-pointer flex items-center gap-2"
              >
                {isChangingPass ? (
                  <>
                    <Loader2 className="w-3.5 h-3.5 animate-spin" />
                    กำลังบันทึกรหัสผ่าน...
                  </>
                ) : (
                  <>
                    <KeyRound className="w-3.5 h-3.5" />
                    บันทึกรหัสผ่านใหม่
                  </>
                )}
              </button>
            </div>
          </form>
        )}
      </div>
    </div>
  )
}
