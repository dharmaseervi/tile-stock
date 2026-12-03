import { useState } from "react";
import {
  View, Text, TextInput, TouchableOpacity,
  KeyboardAvoidingView, Platform, ActivityIndicator, ScrollView,
} from "react-native";
import { useRouter } from "expo-router";
import { StatusBar } from "expo-status-bar";
import { useSafeAreaInsets } from "react-native-safe-area-context";
import { api } from "@/lib/api";
import { C } from "@/lib/theme";

export default function ForgotPasswordScreen() {
  const router = useRouter();
  const insets = useSafeAreaInsets();
  const [email, setEmail] = useState("");
  const [busy, setBusy] = useState(false);
  const [sent, setSent] = useState(false);
  const [error, setError] = useState("");

  async function submit() {
    if (!email.trim()) {
      setError("ENTER THE EMAIL YOU SIGN IN WITH");
      return;
    }
    setBusy(true);
    setError("");
    try {
      await api.forgotPassword(email.trim().toLowerCase());
      setSent(true);
    } catch (err: any) {
      setError((err.message || "COULDN'T SEND THE LINK").toUpperCase());
    } finally {
      setBusy(false);
    }
  }

  return (
    <KeyboardAvoidingView
      behavior={Platform.OS === "ios" ? "padding" : undefined}
      className="flex-1 bg-bg"
    >
      <StatusBar style="light" />
      <ScrollView
        contentContainerStyle={{ flexGrow: 1, justifyContent: "center", paddingHorizontal: 22, paddingTop: insets.top }}
        keyboardShouldPersistTaps="handled"
      >
        <View className="mb-10">
          <Text className="font-mono text-[10px] tracking-[1.6px] text-ink-3">ACCOUNT</Text>
          <Text className="mt-3 font-sans-sb text-[32px] leading-[36px] tracking-[-1px] text-ink-hi">
            Forgotten your{"\n"}password
          </Text>
          <View className="mt-5 h-[3px] w-16 bg-accent" />
        </View>

        {sent ? (
          <>
            <Text className="font-sans text-[15px] leading-[22px] text-ink">
              If that address has an account, a reset link is on its way. It
              works for one hour.
            </Text>
            <Text className="mt-4 font-mono text-[10px] leading-[16px] tracking-[0.6px] text-ink-4">
              NOTHING ARRIVES? YOUR SHOP OWNER CAN HAND YOU A RESET LINK FROM
              SETTINGS → STAFF ON THE WEB APP.
            </Text>
            <TouchableOpacity
              onPress={() => router.replace("/(auth)/login")}
              activeOpacity={0.85}
              className="mt-8 items-center bg-accent py-4"
            >
              <Text className="font-sans-m text-[14px] text-onAccent">Back to sign in</Text>
            </TouchableOpacity>
          </>
        ) : (
          <>
            <Text className="mb-7 font-sans text-[14px] leading-[21px] text-ink-3">
              Enter the email you sign in with and we&apos;ll send a link to
              choose a new password.
            </Text>

            <View className="mb-6">
              <Text className="mb-2 font-mono text-[10px] tracking-[1.6px] text-ink-3">EMAIL</Text>
              <TextInput
                value={email}
                onChangeText={setEmail}
                placeholder="you@shop.com"
                placeholderTextColor={C.ink4}
                autoCapitalize="none"
                autoComplete="email"
                keyboardType="email-address"
                className="border border-rule bg-field px-3.5 py-3.5 font-sans text-[15px] text-ink"
              />
            </View>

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
                <Text className="font-sans-m text-[14px] text-onAccent">Send reset link</Text>
              )}
            </TouchableOpacity>

            <TouchableOpacity onPress={() => router.back()} activeOpacity={0.7} className="mt-8 items-center">
              <Text className="font-mono text-[10px] tracking-[1.2px] text-ink-3">
                REMEMBERED IT · <Text className="text-accent">SIGN IN</Text>
              </Text>
            </TouchableOpacity>
          </>
        )}
      </ScrollView>
    </KeyboardAvoidingView>
  );
}
