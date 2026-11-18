import { Nav } from "@/components/Nav";
import { Hero } from "@/components/Hero";
import { Features } from "@/components/Features";
import { Understands } from "@/components/Understands";
import { Night } from "@/components/Night";
import { Sunrise } from "@/components/Sunrise";
import { GetStarted } from "@/components/GetStarted";
import { Faq } from "@/components/Faq";
import { Footer } from "@/components/Footer";
import { Reveal } from "@/components/Reveal";

export default function Home() {
  return (
    <>
      <Nav />
      <main>
        <Hero />
        <Features />
        <Understands />
        <Night />
        <GetStarted />
        <Sunrise />
        <Faq />
      </main>
      <Footer />
      <Reveal />
    </>
  );
}
