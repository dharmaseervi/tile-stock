import { useState } from "react";
import {
  View, Text, TextInput, TouchableOpacity, Alert,
  KeyboardAvoidingView, Platform, ActivityIndicator, ScrollView,
} from "react-native";
import { useRouter } from "expo-router";
import { api } from "@/lib/api";
import { C } from "@/lib/theme";

function Field({ label, value, onChange, placeholder }: {
  label: string; value: string; onChange: (v: string) => void; placeholder: string;
}) {
  return (
    <View className="mb-5">
      <Text className="mb-2 font-mono text-[10px] tracking-[1.6px] text-ink-3">{label}</Text>
      <TextInput
        value={value}
        onChangeText={onChange}
        placeholder={placeholder}
        placeholderTextColor={C.ink4}
        secureTextEntry
        autoCapitalize="none"
        className="border border-rule bg-field px-3.5 py-3.5 font-sans text-[15px] text-ink"
      />
    </View>
  );
}

export default function ChangePasswordScreen() {
  const router = useRouter();
  const [current, setCurrent] = useState("");
  const [next, setNext] = useState("");
  const [confirm, setConfirm] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  async function submit() {
    if (!current || !next) {
      setError("FILL IN BOTH PASSWORDS");
      return;
    }
    if (next.length < 8) {
      setError("THE NEW PASSWORD NEEDS AT LEAST 8 CHARACTERS");
      return;
    }
    if (next !== confirm) {
      setError("THE TWO NEW PASSWORDS DON'T MATCH");
      return;
    }
    setBusy(true);
    setError("");
    try {
      await api.changePassword(current, next);
      Alert.alert(
        "Password changed",
        "Your other devices have been signed out. This one stays signed in.",
        [{ text: "Done", onPress: () => router.back() }],
      );
    } catch (err: any) {
      setError((err.message || "COULDN'T CHANGE IT").toUpperCase());
    } finally {
      setBusy(false);
    }
  }

  return (
    <KeyboardAvoidingView
      behavior={Platform.OS === "ios" ? "padding" : undefined}
      className="flex-1 bg-bg"
    >
      <ScrollView
        contentContainerStyle={{ paddingHorizontal: 22, paddingTop: 24, paddingBottom: 40 }}
        keyboardShouldPersistTaps="handled"
      >
        <Text className="mb-7 font-sans text-[14px] leading-[21px] text-ink-3">
          You need your current password to change it, so a phone left unlocked
          can&apos;t be used to take the account over.
        </Text>

        <Field label="CURRENT PASSWORD" value={current} onChange={setCurrent} placeholder="••••••••" />
        <Field label="NEW PASSWORD" value={next} onChange={setNext} placeholder="At least 8 characters" />
        <Field label="REPEAT NEW PASSWORD" value={confirm} onChange={setConfirm} placeholder="••••••••" />

        {!!error && (
          <Text className="mb-4 font-mono text-[10px] leading-[15px] tracking-[1px] text-red">
            {error}
          </Text>
        )}

        <TouchableOpacity
          onPress={submit}
          disabled={busy}
          activeOpacity={0.85}
          className="items-center bg-accent py-4"
          style={{ opacity: busy ? 0.6 : 1 }}
        >
          {busy ? (
            <ActivityIndicator color={C.onAccent} />
          ) : (
            <Text className="font-sans-m text-[14px] text-onAccent">Change password</Text>
          )}
        </TouchableOpacity>

        <Text className="mt-4 font-mono text-[10px] leading-[16px] tracking-[0.6px] text-ink-4">
          EVERY OTHER DEVICE SIGNED IN TO THIS ACCOUNT WILL BE SIGNED OUT.
          THIS ONE STAYS SIGNED IN.
        </Text>
      </ScrollView>
    </KeyboardAvoidingView>
  );
}
