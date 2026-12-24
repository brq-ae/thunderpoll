<script lang="ts">
  import { language, other, t } from './i18n';
  import Brand from './lib/Brand.svelte';
  import Credit from './lib/Credit.svelte';

  let { name, contact, cloudflare }: { name: string; contact: string; cloudflare: boolean } = $props();
  const link = $derived(/^[^\s@:/?]+@[^\s@:/?]+\.[^\s@:/?]+$/.test(contact) ? `mailto:${contact}` : /^https?:\/\/\S+$/.test(contact) ? contact : '');
</script>

<svelte:head><title>{t('privacy')}</title></svelte:head>

{#snippet reach()}{#if link}<a href={link} dir="ltr">{contact}</a>{:else}<bdi>{contact}</bdi>{/if}{/snippet}

<!-- The words live here, not in i18n.ts, so phones joining an event never download them. -->
<div class="page">
  <header><Brand href="/" /><a href="/privacy?lang={other}" lang={other} hreflang={other}>{t('otherLanguage')}</a></header>
  <main>
    <h1>{t('privacy')}</h1>
    {#if language === 'ar'}
      <p>{#if name}يدير هذا الموقع <bdi>{name}</bdi>.{:else}لم يُضِف مدير هذا الموقع اسمه بعد.{/if}
        {#if contact}للتواصل: {@render reach()}{/if}</p>
      <h2>عند الانضمام إلى فعالية</h2>
      <p>لا تحتاج إلى حساب، ولا نسألك عن اسمك. يربط رمز عشوائي في ملف تعريف ارتباط بين إجاباتك أثناء الفعالية، ويُزال هذا الربط عند انتهائها. تبقى الإجابات لدى المضيف كنتائج إلى أن يحذف الفعالية.</p>
      <p>في الفعاليات التي تتضمن مسابقة، تحصل على اسم مستعار يمكنك تغييره. قد يظهر الاسم ونتيجتك على الشاشة الكبيرة. بعد يوم من انتهاء الفعالية، لا يبقى أي ربط بينهما وبين هاتفك. وبعد 30 يومًا، تُحذف الأسماء والإجابات المكتوبة. أما الكلمات المرسلة إلى سحابة الكلمات والإجابات التي تكتبها بكلماتك فتبقى مع النتائج مثل الإجابات الأخرى. ويمكن للمضيف عرض الإجابات المكتوبة على الشاشة الكبيرة، دون اسمك أبدًا.</p>
      <p>الأسئلة التي ترسلها إلى المضيف مجهولة المصدر ما لم تضف اسمك. يراها كل من في الفعالية بعد الموافقة عليها، ويمكن للمضيف عرض أحدها على الشاشة الكبيرة. عند انتهاء الفعالية، لا يبقى أي ربط بين السؤال وهاتفك، ويبقى مع النتائج مع عدد الإعجابات. ويُحذف الاسم المضاف إلى السؤال بعد 30 يومًا.</p>
      <h2>إذا كنت مضيفًا</h2>
      <p>نحتفظ باسم المستخدم، ونسخة مشفّرة من كلمة المرور لا يمكن قراءتها، وفعالياتك ونتائجها. تُبقيك ملفات تعريف الارتباط مسجّل الدخول وتتعرّف على جهازك. لحذف حسابك، تواصل معنا.</p>
      <p>يمكنك استعادة الفعالية المحذوفة خلال ساعة، وبعدها تُحذف هي ونتائجها نهائيًا. ويمكن استعادة السؤال المحذوف خلال يوم واحد.</p>
      <h2>من المهم أن تعرف</h2>
      <p>الإجابات ليست مجهولة المصدر تمامًا. أثناء الفعالية، يستطيع من يدير الخادم ربط الإجابات بجهاز معيّن. وتُحذف النسخ الاحتياطية التي ينشئها التطبيق بعد 30 يومًا.</p>
      <p>لا نبيع البيانات، ولا نعرض إعلانات، ولا نتتبّعك. إذا غيّرت اللغة، يتذكّر ملف تعريف ارتباط اختيارك.</p>
      <p>{#if cloudflare}تساعد Cloudflare في إيصال هذا الموقع وحمايته. وهي ترى عنوانك على الإنترنت، وقد تعالج البيانات في بلدان أخرى، وقد تستخدم ملفات تعريف ارتباط خاصة بها للحماية.{:else}الخدمات التي تصلك بهذا الموقع ترى عنوانك على الإنترنت.{/if}</p>
      <p>يمكنك أن تطلب منا عرض معلوماتك أو تصحيحها أو حذفها.</p>
    {:else}
      <p>{#if name}This site is run by <bdi>{name}</bdi>.{:else}Whoever runs this site has not added their name yet.{/if}
        {#if contact}Contact: {@render reach()}{/if}</p>
      <h2>If you're joining an event</h2>
      <p>You don't need an account, and we don't ask for your name. A random code in a cookie links your answers while the event is running. When the event ends, that link is removed. The host keeps the answers as results until they delete the event.</p>
      <p>In an event with a quiz you get a made-up name, which you can change. The name and your score can appear on the big screen. A day after the event ends, they are no longer linked to your phone. After 30 days, names and typed answers are deleted. Words sent to a word cloud and answers written in your own words stay with the results, like other answers. The host can show written answers on the big screen, never with your name.</p>
      <p>Questions you send to the host are anonymous unless you add your name. Everyone in the event can see them once they are approved, and the host can show one on the big screen. When the event ends, a question is no longer linked to your phone; it stays with the results, with the number of likes. A name added to a question is deleted after 30 days.</p>
      <h2>If you're a host</h2>
      <p>We keep your username, a scrambled copy of your password, your events and their results. Cookies keep you signed in and recognise your device. To have your account deleted, contact us.</p>
      <p>A deleted event can be brought back for an hour; after that, it and its results are gone for good. A deleted question can be brought back for a day.</p>
      <h2>Good to know</h2>
      <p>This isn't completely anonymous. While an event is running, whoever runs the server could connect answers to a device. Backup copies made by the app are deleted after 30 days.</p>
      <p>We don't sell data, show ads or track you. If you change the language, a cookie remembers your choice.</p>
      <p>{#if cloudflare}Cloudflare helps deliver and protect this site. It sees your internet address, may handle data in other countries and may set its own security cookies.{:else}The services that connect you to this site see your internet address.{/if}</p>
      <p>You can ask us to show, correct or delete your information.</p>
    {/if}
  </main>
  <Credit here />
</div>

<style>
  .page {
    max-width: 40rem;
    margin: 0 auto;
    padding: 0.75rem 1.25rem;
  }
  header {
    display: flex;
    justify-content: space-between;
    align-items: center;
  }
  header > a {
    padding-block: 0.625rem;
  }
  main {
    margin-block: 1rem 2rem;
    overflow-wrap: anywhere;
  }
  h1 {
    margin: 0 0 1rem;
    font-size: 1.75rem;
  }
  h2 {
    margin: 1.75rem 0 0.25rem;
    font-size: 1.125rem;
  }
  p {
    margin: 0 0 0.75rem;
  }
</style>
